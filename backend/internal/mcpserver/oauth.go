package mcpserver

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (s *Server) handleWellKnownProtectedResource(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"resource":                 s.cfg.PublicBaseURL + "/mcp",
		"authorization_servers":    []string{s.cfg.PublicBaseURL},
		"bearer_methods_supported": []string{"header"},
		"scopes_supported":         []string{"mcp"},
		"resource_name":            s.cfg.BrandName + " 远程 MCP 插件",
	})
}

func (s *Server) handleWellKnownAuthorizationServer(w http.ResponseWriter, _ *http.Request) {
	base := s.cfg.PublicBaseURL
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/oauth/authorize",
		"token_endpoint":                        base + "/oauth/token",
		"registration_endpoint":                 base + "/oauth/register",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
		"scopes_supported":                      []string{"mcp"},
	})
}

func (s *Server) handleOAuthRegister(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		ClientName   string   `json:"client_name"`
		RedirectURIs []string `json:"redirect_uris"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_client_metadata", "error_description": "客户端注册请求格式无效"})
		return
	}
	if len(req.RedirectURIs) == 0 || len(req.RedirectURIs) > 10 {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_redirect_uri", "error_description": "必须提供 1 到 10 个合法的回调地址"})
		return
	}
	cleaned := make([]string, 0, len(req.RedirectURIs))
	for _, raw := range req.RedirectURIs {
		if err := validateOAuthRedirectURI(raw); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_redirect_uri", "error_description": err.Error()})
			return
		}
		cleaned = append(cleaned, strings.TrimSpace(raw))
	}
	clientName := defaultStr(req.ClientName, "外部 AI 客户端")
	rec, err := s.store.RegisterOAuthClient(truncateText(clientName, 80), cleaned)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error", "error_description": "客户端注册失败"})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  rec.ClientID,
		"client_name":                rec.ClientName,
		"redirect_uris":              rec.RedirectURIs,
		"grant_types":                []string{"authorization_code"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

func (s *Server) handleOAuthAuthorize(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	sess, err := s.readSession(r)
	if err != nil {
		prefix := s.cfg.PublicPathPrefix()
		next := prefix + r.URL.RequestURI()
		http.Redirect(w, r, prefix+"/auth/login?next="+url.QueryEscape(next), http.StatusFound)
		return
	}

	if r.Method == http.MethodGet {
		q := r.URL.Query()
		client, redirectURI, codeChallenge, state, scope, validErr := s.validateOAuthAuthorizeParams(
			q.Get("client_id"), q.Get("redirect_uri"), q.Get("response_type"),
			q.Get("code_challenge"), q.Get("code_challenge_method"), q.Get("state"), q.Get("scope"),
		)
		if validErr != nil {
			http.Error(w, validErr.Error(), http.StatusBadRequest)
			return
		}
		csrf, _ := randomHex(16)
		http.SetCookie(w, &http.Cookie{
			Name:     "huabu_mcp_oauth_csrf",
			Value:    csrf,
			Path:     "/oauth/authorize",
			MaxAge:   600,
			HttpOnly: true,
			Secure:   s.cfg.SecureCookie,
			SameSite: http.SameSiteLaxMode,
		})
		s.renderOAuthConsentPage(w, sess, client, redirectURI, codeChallenge, state, scope, csrf)
		return
	}

	if err := r.ParseForm(); err != nil {
		http.Error(w, "表单提交无效", http.StatusBadRequest)
		return
	}
	csrfCookie, err := r.Cookie("huabu_mcp_oauth_csrf")
	if err != nil || csrfCookie.Value == "" || csrfCookie.Value != r.FormValue("csrf") {
		http.Error(w, "授权表单已失效，请重新发起授权", http.StatusForbidden)
		return
	}
	client, redirectURI, codeChallenge, state, scope, validErr := s.validateOAuthAuthorizeParams(
		r.FormValue("client_id"), r.FormValue("redirect_uri"), "code",
		r.FormValue("code_challenge"), "S256", r.FormValue("state"), r.FormValue("scope"),
	)
	if validErr != nil {
		http.Error(w, validErr.Error(), http.StatusBadRequest)
		return
	}
	target, _ := url.Parse(redirectURI)
	q := target.Query()
	if state != "" {
		q.Set("state", state)
	}
	if r.FormValue("decision") != "approve" {
		q.Set("error", "access_denied")
		q.Set("error_description", "用户取消了本次授权")
		target.RawQuery = q.Encode()
		http.Redirect(w, r, target.String(), http.StatusFound)
		return
	}

	dailyCredits, _ := strconv.ParseInt(strings.TrimSpace(r.FormValue("daily_credits")), 10, 64)
	if dailyCredits < 0 {
		dailyCredits = s.cfg.DefaultDailyCredits
	}
	rpmLimit, _ := strconv.Atoi(strings.TrimSpace(r.FormValue("rpm_limit")))
	if rpmLimit <= 0 || rpmLimit > 120 {
		rpmLimit = s.cfg.DefaultRequestsPerMin
	}

	code, err := s.store.CreateOAuthCode(OAuthCodeRecord{
		ClientID:               client.ClientID,
		UserID:                 sess.UserID,
		RedirectURI:            redirectURI,
		CodeChallenge:          codeChallenge,
		Scope:                  scope,
		DailyLimitMicrocredits: dailyCredits * CreditScale,
		RPMLimit:               rpmLimit,
		ExpiresAt:              s.now().Add(s.cfg.OAuthAuthCodeTTL),
	})
	if err != nil {
		http.Error(w, "生成授权码失败，请重试", http.StatusInternalServerError)
		return
	}
	q.Set("code", code)
	target.RawQuery = q.Encode()
	http.Redirect(w, r, target.String(), http.StatusFound)
}

func (s *Server) handleOAuthToken(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "error_description": "无法解析令牌请求"})
		return
	}
	grantType := strings.TrimSpace(r.FormValue("grant_type"))
	if grantType != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "unsupported_grant_type", "error_description": "仅支持 authorization_code 授权模式"})
		return
	}
	code := strings.TrimSpace(r.FormValue("code"))
	clientID := strings.TrimSpace(r.FormValue("client_id"))
	redirectURI := strings.TrimSpace(r.FormValue("redirect_uri"))
	codeVerifier := strings.TrimSpace(r.FormValue("code_verifier"))
	if code == "" || clientID == "" || redirectURI == "" || codeVerifier == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_request", "error_description": "缺少必填授权参数"})
		return
	}
	rec, err := s.store.ConsumeOAuthCode(code, s.now())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": err.Error()})
		return
	}
	if rec.ClientID != clientID || rec.RedirectURI != redirectURI {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "客户端信息与授权码不匹配"})
		return
	}
	if !verifyPKCES256(codeVerifier, rec.CodeChallenge) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant", "error_description": "PKCE 安全校验未通过"})
		return
	}
	clientName := "外部 AI 客户端"
	if client, err := s.store.GetOAuthClient(clientID); err == nil && client != nil {
		clientName = client.ClientName
	}
	expiresAt := s.now().Add(s.cfg.OAuthAccessTokenTTL)
	plaintext, _, err := s.store.CreateToken(
		rec.UserID,
		clientName+"（OAuth 授权）",
		"oauth",
		clientName,
		rec.DailyLimitMicrocredits,
		rec.RPMLimit,
		&expiresAt,
	)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "server_error", "error_description": "签发访问令牌失败"})
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": plaintext,
		"token_type":   "Bearer",
		"expires_in":   int64(s.cfg.OAuthAccessTokenTTL.Seconds()),
		"scope":        defaultStr(rec.Scope, "mcp"),
	})
}

func (s *Server) validateOAuthAuthorizeParams(clientID, redirectURI, responseType, codeChallenge, challengeMethod, state, scope string) (*OAuthClientRecord, string, string, string, string, error) {
	if strings.TrimSpace(responseType) != "code" {
		return nil, "", "", "", "", errors.New("仅支持 response_type=code")
	}
	if strings.TrimSpace(codeChallenge) == "" || strings.TrimSpace(challengeMethod) != "S256" {
		return nil, "", "", "", "", errors.New("必须使用 PKCE S256 安全校验")
	}
	client, err := s.store.GetOAuthClient(clientID)
	if err != nil || client == nil {
		return nil, "", "", "", "", errors.New("未注册的外部客户端 client_id")
	}
	redirectURI = strings.TrimSpace(redirectURI)
	matched := false
	for _, allowed := range client.RedirectURIs {
		if allowed == redirectURI {
			matched = true
			break
		}
	}
	if !matched {
		return nil, "", "", "", "", errors.New("回调地址未在该客户端允许列表中")
	}
	return client, redirectURI, strings.TrimSpace(codeChallenge), strings.TrimSpace(state), defaultStr(scope, "mcp"), nil
}

func validateOAuthRedirectURI(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" {
		return errors.New("回调地址格式无效")
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	// Allow loopback http/https, public https, or native desktop app custom schemes (e.g. cursor://, vscode://).
	if scheme == "https" {
		if host == "" {
			return errors.New("HTTPS 回调地址缺少域名")
		}
		return nil
	}
	if scheme == "http" {
		if host == "localhost" || host == "127.0.0.1" || host == "::1" {
			return nil
		}
		return errors.New("HTTP 回调地址仅允许本机回环地址（localhost / 127.0.0.1）")
	}
	if scheme == "javascript" || scheme == "data" || scheme == "file" {
		return errors.New("不允许使用不安全的回调协议")
	}
	return nil
}

func verifyPKCES256(verifier, challenge string) bool {
	if len(verifier) < 43 || len(verifier) > 128 {
		return false
	}
	sum := sha256.Sum256([]byte(verifier))
	computed := base64.RawURLEncoding.EncodeToString(sum[:])
	return computed == strings.TrimSpace(challenge)
}

func (s *Server) renderOAuthConsentPage(w http.ResponseWriter, sess *sessionPayload, client *OAuthClientRecord, redirectURI, codeChallenge, state, scope, csrf string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	brand := html.EscapeString(s.cfg.BrandName)
	clientName := html.EscapeString(client.ClientName)
	userLabel := html.EscapeString(defaultStr(sess.DisplayName, sess.Username))
	body := fmt.Sprintf(`<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8" />
<meta name="viewport" content="width=device-width,initial-scale=1" />
<title>三方智能体mcp 授权确认 · %s</title>
<style>
  :root{--bg:#ffffff;--surface:#f6f6f8;--card:#ffffff;--border:rgba(17,17,17,.12);--fg:#17171a;--muted:#6b7280;--btn-bg:#17171a;--btn-fg:#ffffff;--sec-bg:#f2f2f5;--sec-fg:#17171a;}
  @media (prefers-color-scheme:dark){:root{--bg:#0f0f11;--surface:#18181b;--card:#18181b;--border:rgba(255,255,255,.1);--fg:#f4f4f6;--muted:#a1a1aa;--btn-bg:#f4f4f6;--btn-fg:#17171a;--sec-bg:#27272a;--sec-fg:#f4f4f6;}}
  body{margin:0;background:var(--bg);color:var(--fg);font-family:"Inter","PingFang SC","Microsoft YaHei",system-ui,sans-serif;display:grid;place-items:center;min-height:100vh;padding:24px;}
  .card{width:100%%;max-width:460px;background:var(--card);border:1px solid var(--border);border-radius:16px;padding:28px;box-shadow:0 16px 40px rgba(0,0,0,.14);}
  h1{font-size:20px;margin:0 0 8px;letter-spacing:-0.015em;}
  p{color:var(--muted);font-size:14px;line-height:1.6;margin:0 0 16px;}
  .box{background:var(--surface);border:1px solid var(--border);border-radius:12px;padding:14px 16px;margin-bottom:16px;font-size:13px;line-height:1.7;}
  label{display:block;font-size:13px;color:var(--muted);margin-bottom:6px;}
  input{width:100%%;box-sizing:border-box;background:var(--bg);border:1px solid var(--border);color:var(--fg);border-radius:8px;padding:9px 12px;font-size:14px;margin-bottom:12px;}
  .row{display:grid;grid-template-columns:1fr 1fr;gap:12px;}
  .actions{display:flex;gap:10px;margin-top:8px;}
  button{flex:1;padding:10px 16px;border-radius:8px;border:none;font-size:14px;font-weight:500;cursor:pointer;}
  .approve{background:var(--btn-bg);color:var(--btn-fg);}
  .deny{background:var(--sec-bg);color:var(--sec-fg);}
</style>
</head>
<body>
<div class="card">
  <h1>确认授权三方智能体mcp</h1>
  <p>外部客户端 <strong>%s</strong> 正在请求连接你的 <strong>%s</strong> 账号（当前登录：%s）。</p>
  <div class="box">
    <strong>本次授予的能力范围：</strong><br/>
    · 查询你的可用模型、积分余额与素材库列表<br/>
    · 替你提交图片与视频生成任务（会消耗站内积分）<br/>
    · 随时可在 %s/mcp「三方智能体mcp」页面一键吊销该授权
  </div>
  <form method="POST" action="/oauth/authorize">
    <input type="hidden" name="csrf" value="%s" />
    <input type="hidden" name="client_id" value="%s" />
    <input type="hidden" name="redirect_uri" value="%s" />
    <input type="hidden" name="code_challenge" value="%s" />
    <input type="hidden" name="state" value="%s" />
    <input type="hidden" name="scope" value="%s" />
    <div class="row">
      <div>
        <label>防烧钱每日积分上限（0=不限）</label>
        <input type="number" name="daily_credits" min="0" value="%d" />
      </div>
      <div>
        <label>防刷频率限制（次/分钟）</label>
        <input type="number" name="rpm_limit" min="1" max="120" value="%d" />
      </div>
    </div>
    <div class="actions">
      <button type="submit" name="decision" value="deny" class="deny">拒绝</button>
      <button type="submit" name="decision" value="approve" class="approve">同意授权</button>
    </div>
  </form>
</div>
</body>
</html>`,
		brand, clientName, brand, userLabel, html.EscapeString(strings.TrimRight(s.cfg.MainSitePublicURL, "/")),
		html.EscapeString(csrf), html.EscapeString(client.ClientID), html.EscapeString(redirectURI),
		html.EscapeString(codeChallenge), html.EscapeString(state), html.EscapeString(scope),
		s.cfg.DefaultDailyCredits, s.cfg.DefaultRequestsPerMin,
	)
	_, _ = w.Write([]byte(body))
}
