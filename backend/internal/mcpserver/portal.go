package mcpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/url"
	"strings"
	"time"
)

//go:embed portal_index.html
var portalIndexHTML string

type sessionPayload struct {
	UserID      string `json:"uid"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	ExpiresAt   int64  `json:"exp"`
}

func (s *Server) signSession(p sessionPayload) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	mac.Write([]byte("huabu-mcp-session-v1\n"))
	mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return encoded + "." + sig, nil
}

func (s *Server) readSession(r *http.Request) (*sessionPayload, error) {
	c, err := r.Cookie(mcpSessionCookieName)
	if err != nil || strings.TrimSpace(c.Value) == "" {
		return nil, errors.New("未登录")
	}
	parts := strings.Split(strings.TrimSpace(c.Value), ".")
	if len(parts) != 2 {
		return nil, errors.New("会话无效")
	}
	mac := hmac.New(sha256.New, []byte(s.cfg.SessionSecret))
	mac.Write([]byte("huabu-mcp-session-v1\n"))
	mac.Write([]byte(parts[0]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return nil, errors.New("会话签名无效")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("会话数据损坏")
	}
	var p sessionPayload
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil, errors.New("会话解析失败")
	}
	if p.UserID == "" || s.now().UTC().Unix() > p.ExpiresAt {
		return nil, errors.New("会话已过期")
	}
	return &p, nil
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	next := sanitizeRelativeNext(r.URL.Query().Get("next"))
	state, _ := randomHex(16)
	http.SetCookie(w, &http.Cookie{
		Name:     "huabu_mcp_login_state",
		Value:    state + "|" + base64.RawURLEncoding.EncodeToString([]byte(next)),
		Path:     s.cfg.PublicPathPrefix() + "/auth/callback",
		MaxAge:   300,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	authURL := fmt.Sprintf(
		"%s/api/mcp-bridge/authorize?redirect=%s&state=%s",
		s.cfg.MainSitePublicURL,
		url.QueryEscape(s.cfg.PublicBaseURL+"/auth/callback"),
		url.QueryEscape(state),
	)
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (s *Server) handleAuthCallback(w http.ResponseWriter, r *http.Request) {
	ticket := strings.TrimSpace(r.URL.Query().Get("ticket"))
	state := strings.TrimSpace(r.URL.Query().Get("state"))
	next := "/"
	stateCookie, err := r.Cookie("huabu_mcp_login_state")
	if err != nil || strings.TrimSpace(stateCookie.Value) == "" {
		http.Error(w, "登录校验状态缺失或已过期，请重新发起登录", http.StatusForbidden)
		return
	}
	cookieState, encodedNext, ok := strings.Cut(stateCookie.Value, "|")
	if !ok || cookieState == "" || state == "" || subtle.ConstantTimeCompare([]byte(cookieState), []byte(state)) != 1 {
		http.Error(w, "登录校验状态不匹配，请重试登录", http.StatusForbidden)
		return
	}
	if decoded, decErr := base64.RawURLEncoding.DecodeString(encodedNext); decErr == nil {
		next = sanitizeRelativeNext(string(decoded))
	}
	http.SetCookie(w, &http.Cookie{Name: "huabu_mcp_login_state", Value: "", Path: s.cfg.PublicPathPrefix() + "/auth/callback", MaxAge: -1, HttpOnly: true, Secure: s.cfg.SecureCookie})

	now := s.now()
	payload, err := VerifyBridgeTicket(ticket, s.cfg.BridgeSecret, now)
	if err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	if err := s.store.ConsumeNonce(payload.Nonce, time.Unix(payload.ExpiresAt, 0).UTC(), now); err != nil {
		http.Error(w, err.Error(), http.StatusUnauthorized)
		return
	}
	sessValue, err := s.signSession(sessionPayload{
		UserID:      payload.UserID,
		Username:    payload.Username,
		DisplayName: payload.DisplayName,
		ExpiresAt:   now.Add(s.cfg.SessionTTL).Unix(),
	})
	if err != nil {
		http.Error(w, "创建登录态失败", http.StatusInternalServerError)
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     mcpSessionCookieName,
		Value:    sessValue,
		Path:     "/",
		MaxAge:   int(s.cfg.SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	http.Redirect(w, r, next, http.StatusFound)
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, _ *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     mcpSessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.SecureCookie,
		SameSite: http.SameSiteLaxMode,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) authenticateInternalPortal(w http.ResponseWriter, r *http.Request) (string, bool) {
	if strings.TrimSpace(r.Header.Get("X-Forwarded-For")) != "" {
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "禁止经公网代理访问内部控制台接口"})
		return "", false
	}
	provided := strings.TrimSpace(r.Header.Get("X-MCP-Bridge-Secret"))
	if len(provided) != len(s.cfg.BridgeSecret) || subtle.ConstantTimeCompare([]byte(provided), []byte(s.cfg.BridgeSecret)) != 1 {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "内部桥接密钥无效"})
		return "", false
	}
	userID := strings.TrimSpace(r.Header.Get("X-MCP-User-ID"))
	if userID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少用户标识"})
		return "", false
	}
	return userID, true
}

func (s *Server) handleInternalPortalMe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	userID, ok := s.authenticateInternalPortal(w, r)
	if !ok {
		return
	}
	s.servePortalMeForUser(w, r, userID)
}

func (s *Server) handleInternalPortalTokens(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.authenticateInternalPortal(w, r)
	if !ok {
		return
	}
	s.servePortalTokensForUser(w, r, userID)
}

func (s *Server) handleInternalPortalTokenByID(w http.ResponseWriter, r *http.Request) {
	userID, ok := s.authenticateInternalPortal(w, r)
	if !ok {
		return
	}
	s.servePortalTokenByIDForUser(w, r, userID, "/internal/portal/tokens/")
}

func (s *Server) handlePortalMe(w http.ResponseWriter, r *http.Request) {
	sess, err := s.readSession(r)
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"brandName":     s.cfg.BrandName,
			"mcpUrl":        s.cfg.PublicBaseURL + "/mcp",
			"mainSiteUrl":   s.cfg.MainSitePublicURL,
		})
		return
	}
	s.servePortalMeForUser(w, r, sess.UserID)
}

func (s *Server) servePortalMeForUser(w http.ResponseWriter, r *http.Request, userID string) {
	acct, err := s.bridge.GetAccount(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	now := s.now()
	tokens, err := s.store.ListTokensForUser(userID, now)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "读取密钥列表失败"})
		return
	}
	usage, err := s.store.ListUsageForUser(userID, 30)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "读取调用记录失败"})
		return
	}
	todaySpent := s.store.TodaySpentForUser(userID, now)
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":         true,
		"brandName":             defaultStr(acct.BrandName, s.cfg.BrandName),
		"mcpUrl":                s.cfg.PublicBaseURL + "/mcp",
		"mainSiteUrl":           s.cfg.MainSitePublicURL,
		"account":               acct,
		"todaySpentCredits":     FormatCredits(todaySpent),
		"defaultDailyCredits":   s.cfg.DefaultDailyCredits,
		"defaultRequestsPerMin": s.cfg.DefaultRequestsPerMin,
		"tokens":                tokens,
		"usage":                 usage,
	})
}

func (s *Server) handlePortalTokens(w http.ResponseWriter, r *http.Request) {
	sess, err := s.readSession(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先使用主站账号登录"})
		return
	}
	s.servePortalTokensForUser(w, r, sess.UserID)
}

func (s *Server) servePortalTokensForUser(w http.ResponseWriter, r *http.Request, userID string) {
	switch r.Method {
	case http.MethodPost:
		var req struct {
			Name         string `json:"name"`
			DailyCredits int64  `json:"dailyCredits"`
			RPMLimit     int    `json:"rpmLimit"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式无效"})
			return
		}
		name := truncateText(defaultStr(req.Name, "三方智能体mcp 密钥"), 60)
		if req.DailyCredits < 0 || req.DailyCredits > 1_000_000 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "每日积分上限需在 0 到 1000000 之间（0 表示不限）"})
			return
		}
		if req.RPMLimit <= 0 || req.RPMLimit > 120 {
			req.RPMLimit = s.cfg.DefaultRequestsPerMin
		}
		plaintext, rec, err := s.store.CreateToken(userID, name, "api_key", "", req.DailyCredits*CreditScale, req.RPMLimit, nil)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": "创建密钥失败"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{
			"token":  plaintext,
			"record": rec,
		})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func (s *Server) handlePortalTokenByID(w http.ResponseWriter, r *http.Request) {
	sess, err := s.readSession(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "请先登录"})
		return
	}
	s.servePortalTokenByIDForUser(w, r, sess.UserID, "/portal-api/tokens/")
}

func (s *Server) servePortalTokenByIDForUser(w http.ResponseWriter, r *http.Request, userID, prefix string) {
	tokenID := strings.TrimPrefix(r.URL.Path, prefix)
	tokenID = strings.TrimSpace(strings.Trim(tokenID, "/"))
	if tokenID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "缺少密钥 ID"})
		return
	}
	switch r.Method {
	case http.MethodDelete:
		if err := s.store.RevokeToken(userID, tokenID, s.now()); err != nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"revoked": true})
	case http.MethodPatch:
		var req struct {
			Name         *string `json:"name,omitempty"`
			DailyCredits *int64  `json:"dailyCredits,omitempty"`
			RPMLimit     *int    `json:"rpmLimit,omitempty"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式无效"})
			return
		}
		if req.Name == nil && req.DailyCredits == nil && req.RPMLimit == nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "请至少修改密钥名称、每日积分上限或频率上限中的一项"})
			return
		}
		var trimmedName *string
		if req.Name != nil {
			v := truncateText(*req.Name, 60)
			if v == "" {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "密钥名称不能为空"})
				return
			}
			trimmedName = &v
		}
		var dailyMicro *int64
		if req.DailyCredits != nil {
			if *req.DailyCredits < 0 || *req.DailyCredits > 1_000_000 {
				writeJSON(w, http.StatusBadRequest, map[string]any{"error": "每日积分上限需在 0 到 1000000 之间（0 表示不限）"})
				return
			}
			m := *req.DailyCredits * CreditScale
			dailyMicro = &m
		}
		if req.RPMLimit != nil && (*req.RPMLimit < 1 || *req.RPMLimit > 120) {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": "频率上限需在 1 到 120 次/分钟之间"})
			return
		}
		rec, err := s.store.UpdateToken(userID, tokenID, trimmedName, dailyMicro, req.RPMLimit, s.now())
		if err != nil {
			status := http.StatusInternalServerError
			if errors.Is(err, ErrTokenNotFound) {
				status = http.StatusNotFound
			}
			writeJSON(w, status, map[string]any{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"updated": true,
			"record":  rec,
		})
	default:
		w.WriteHeader(http.StatusMethodNotAllowed)
	}
}

func sanitizeRelativeNext(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return "/"
	}
	return raw
}

func (s *Server) handlePortalIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	// 默认统一跳转到画布APP内嵌工作台「三方智能体mcp」，无需单独登录。
	if r.URL.Query().Get("standalone") != "1" && s.cfg.MainSitePublicURL != "" {
		w.Header().Set("Cache-Control", "no-store")
		http.Redirect(w, r, strings.TrimRight(s.cfg.MainSitePublicURL, "/")+"/mcp", http.StatusFound)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	brand := html.EscapeString(s.cfg.BrandName)
	mcpURL := html.EscapeString(s.cfg.PublicBaseURL + "/mcp")
	mainURL := html.EscapeString(s.cfg.MainSitePublicURL)
	page := strings.NewReplacer(
		"__BRAND__", brand,
		"__MCP_URL__", mcpURL,
		"__MAIN_URL__", mainURL,
	).Replace(portalIndexHTML)
	_, _ = w.Write([]byte(page))
}
