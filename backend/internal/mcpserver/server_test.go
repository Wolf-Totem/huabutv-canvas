package mcpserver

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func signTestTicket(t *testing.T, secret string, p TicketPayload) string {
	t.Helper()
	raw, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding.EncodeToString(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(mcpTicketSignatureDomain))
	mac.Write([]byte(enc))
	return enc + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func newTestMCPServer(t *testing.T) (*Server, *httptest.Server, string) {
	t.Helper()
	secret := "test-bridge-secret-0123456789abcdef"
	mockBackend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-MCP-Bridge-Secret") != secret {
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 401, "msg": "bad bridge secret"})
			return
		}
		uid := r.Header.Get("X-MCP-User-ID")
		if uid == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/account":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"userId":                uid,
					"username":              "laoxiong",
					"displayName":           "老兄",
					"userGroup":             "vip",
					"availableMicrocredits": 500_000_000,
					"availableCredits":      "500",
					"reservedCredits":       "0",
					"brandName":             "画布APP",
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/models":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"brandName": "画布APP",
					"models": []map[string]any{
						{"channelId": "ch-1", "modelKey": "flux-pro", "displayName": "Flux Pro", "capability": "image", "priceLabel": "10 积分/张"},
						{"channelId": "ch-2", "modelKey": "seedance-2.0", "displayName": "Seedance 2.0", "capability": "video", "priceLabel": "30 积分/条"},
					},
				},
			})
		case r.Method == http.MethodPost && r.URL.Path == "/api/internal/mcp-bridge/tasks":
			var body BridgeTaskRequest
			_ = json.NewDecoder(r.Body).Decode(&body)
			charge := int64(10_000_000)
			if body.Kind == "video" {
				charge = 30_000_000
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"id":                           "task-" + body.Kind + "-1",
					"status":                       "queued",
					"stage":                        "排队中",
					"progress":                     0,
					"type":                         "canvas_" + body.Kind,
					"model":                        defaultStr(body.Model, "flux-pro"),
					"prompt":                       body.Prompt,
					"authorizedChargeMicrocredits": charge,
					"outputs":                      []any{},
					"createdAt":                    time.Now().UTC(),
				},
			})
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/internal/mcp-bridge/tasks/"):
			taskID := strings.TrimPrefix(r.URL.Path, "/api/internal/mcp-bridge/tasks/")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 0,
				"data": map[string]any{
					"id":       taskID,
					"status":   "succeeded",
					"stage":    "已完成",
					"progress": 100,
					"model":    "flux-pro",
					"outputs": []map[string]any{
						{"resourceId": "res-out-1", "kind": "image", "url": "https://m.huabu.app/out/1.png"},
					},
				},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/tasks":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"tasks": []map[string]any{{"id": "task-image-1", "status": "succeeded"}}}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/references":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"items": []map[string]any{{"assetId": "a1", "resourceId": "r1", "name": "主角定妆照", "kind": "image", "url": "https://m.huabu.app/r1.png"}}, "page": 1, "pageSize": 20, "total": 1, "hasMore": false}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/dramas":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"items": []map[string]any{{"projectId": "drama-1", "name": "雨夜侠客", "status": "paused", "episodeCount": 3}}, "total": 1}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/internal/mcp-bridge/dramas":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"project": map[string]any{"id": "drama-new-1", "name": body["name"]}, "start": body["start"]}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"project": map[string]any{"id": "drama-1", "name": "雨夜侠客"}, "episodes": []map[string]any{{"id": "ep-1", "number": 1, "title": "第一章"}}}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/cast":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"cast": []map[string]any{{"id": "c-1", "kind": "character", "name": "林宇"}}}})
		case r.Method == http.MethodGet && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/episodes/ep-1":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"episode": map[string]any{"id": "ep-1", "title": "第一章"}, "shots": []map[string]any{{"id": "shot-1", "action": "雨夜拔剑"}}, "segments": []map[string]any{{"index": 0, "videoPrompt": "古风中景"}}}})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/shots/shot-1":
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"shot": map[string]any{"id": "shot-1", "action": body["action"]}}})
		case r.Method == http.MethodPatch && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/episodes/ep-1/segments/0":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"saved": true, "segmentIndex": 0}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/episodes/ep-1/segments/generate":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"queued": 1}})
		case r.Method == http.MethodPost && r.URL.Path == "/api/internal/mcp-bridge/dramas/drama-1/episodes/ep-1/segments/prompts":
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "data": map[string]any{"queued": 1}})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(mockBackend.Close)

	cfg := Config{
		ListenAddr:            ":0",
		PublicBaseURL:         "https://mcp.huabu.app",
		MainSitePublicURL:     "https://huabu.app",
		BackendInternalURL:    mockBackend.URL,
		BridgeSecret:          secret,
		DataDir:               t.TempDir(),
		BrandName:             "画布APP",
		DefaultDailyCredits:   20,
		DefaultRequestsPerMin: 5,
		SessionTTL:            time.Hour,
		OAuthAccessTokenTTL:   time.Hour,
		OAuthAuthCodeTTL:      5 * time.Minute,
	}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(filepath.Join(cfg.DataDir, "huabu-mcp.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	srv := NewServer(cfg, store, NewBridgeClient(mockBackend.URL, secret))
	return srv, mockBackend, secret
}

func callMCP(t *testing.T, h http.Handler, bearer string, payload map[string]any) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(payload)
	req := httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMCPServerEndToEndToolsGuardsAndBrandHygiene(t *testing.T) {
	srv, _, secret := newTestMCPServer(t)

	// 1. Browser root redirects seamlessly to embedded huabu.app/mcp, while ?standalone=1 remains clean & zero 影策.
	rootRec := httptest.NewRecorder()
	srv.ServeHTTP(rootRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rootRec.Code != http.StatusFound || rootRec.Header().Get("Location") != "https://huabu.app/mcp" {
		t.Fatalf("root redirect check failed: status=%d loc=%q", rootRec.Code, rootRec.Header().Get("Location"))
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/?standalone=1", nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "画布APP") || strings.Contains(body, "影策") {
		t.Fatalf("portal page check failed: status=%d", rec.Code)
	}
	for _, clientLabel := range []string{"Trae", "WorkBuddy", "Qoder", "Cherry Studio", "Cursor", "Antigravity"} {
		if !strings.Contains(body, clientLabel) {
			t.Fatalf("portal page missing client option %q", clientLabel)
		}
	}

	// 1b. Internal portal endpoints enforce bridge secret and reject X-Forwarded-For, while serving user directly without cookie.
	fwdReq := httptest.NewRequest(http.MethodGet, "/internal/portal/me", nil)
	fwdReq.Header.Set("X-MCP-Bridge-Secret", secret)
	fwdReq.Header.Set("X-MCP-User-ID", "usr-1")
	fwdReq.Header.Set("X-Forwarded-For", "1.2.3.4")
	fwdRec := httptest.NewRecorder()
	srv.ServeHTTP(fwdRec, fwdReq)
	if fwdRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for forwarded internal portal call, got %d", fwdRec.Code)
	}
	intMeReq := httptest.NewRequest(http.MethodGet, "/internal/portal/me", nil)
	intMeReq.Header.Set("X-MCP-Bridge-Secret", secret)
	intMeReq.Header.Set("X-MCP-User-ID", "usr-1")
	intMeRec := httptest.NewRecorder()
	srv.ServeHTTP(intMeRec, intMeReq)
	if intMeRec.Code != http.StatusOK || !strings.Contains(intMeRec.Body.String(), `"authenticated":true`) || !strings.Contains(intMeRec.Body.String(), "https://mcp.huabu.app/mcp") {
		t.Fatalf("internal portal me failed: status=%d body=%s", intMeRec.Code, intMeRec.Body.String())
	}

	// Regression: creating a token and immediately listing tokens via /internal/portal/me must not deadlock SQLite pool.
	intCreateReq := httptest.NewRequest(http.MethodPost, "/internal/portal/tokens", strings.NewReader(`{"name":"Trae测试","dailyCredits":200,"rpmLimit":10}`))
	intCreateReq.Header.Set("X-MCP-Bridge-Secret", secret)
	intCreateReq.Header.Set("X-MCP-User-ID", "usr-1")
	intCreateReq.Header.Set("Content-Type", "application/json")
	intCreateRec := httptest.NewRecorder()
	srv.ServeHTTP(intCreateRec, intCreateReq)
	if intCreateRec.Code != http.StatusCreated || !strings.Contains(intCreateRec.Body.String(), "hb_mcp_") {
		t.Fatalf("internal portal create token failed: status=%d body=%s", intCreateRec.Code, intCreateRec.Body.String())
	}
	intMeAfterReq := httptest.NewRequest(http.MethodGet, "/internal/portal/me", nil)
	intMeAfterReq.Header.Set("X-MCP-Bridge-Secret", secret)
	intMeAfterReq.Header.Set("X-MCP-User-ID", "usr-1")
	intMeAfterRec := httptest.NewRecorder()
	srv.ServeHTTP(intMeAfterRec, intMeAfterReq)
	if intMeAfterRec.Code != http.StatusOK || !strings.Contains(intMeAfterRec.Body.String(), "Trae测试") {
		t.Fatalf("internal portal me after create token failed: status=%d body=%s", intMeAfterRec.Code, intMeAfterRec.Body.String())
	}

	// 2. Unauthenticated MCP returns 401 with RFC 9728 resource_metadata challenge.
	rec = callMCP(t, srv, "", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "https://mcp.huabu.app/.well-known/oauth-protected-resource") {
		t.Fatalf("expected 401 challenge, got status=%d header=%q", rec.Code, rec.Header().Get("WWW-Authenticate"))
	}

	// 3. SSO callback requires matching state cookie (anti-CSRF), verifies ticket, and prevents replay.
	now := time.Now().UTC()
	ticket := signTestTicket(t, secret, TicketPayload{
		UserID: "usr-1", Username: "laoxiong", DisplayName: "老兄",
		ExpiresAt: now.Add(60 * time.Second).Unix(), Nonce: "nonce-unique-1",
	})
	noStateRec := httptest.NewRecorder()
	srv.ServeHTTP(noStateRec, httptest.NewRequest(http.MethodGet, "/auth/callback?ticket="+url.QueryEscape(ticket), nil))
	if noStateRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without state cookie, got %d", noStateRec.Code)
	}
	stateCookie := &http.Cookie{Name: "huabu_mcp_login_state", Value: "test-state-1|" + base64.RawURLEncoding.EncodeToString([]byte("/"))}
	cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?ticket="+url.QueryEscape(ticket)+"&state=test-state-1", nil)
	cbReq.AddCookie(stateCookie)
	cbRec := httptest.NewRecorder()
	srv.ServeHTTP(cbRec, cbReq)
	if cbRec.Code != http.StatusFound || len(cbRec.Result().Cookies()) == 0 {
		t.Fatalf("sso callback failed: status=%d", cbRec.Code)
	}
	var sessionCookie *http.Cookie
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == mcpSessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatalf("missing %s cookie in %+v", mcpSessionCookieName, cbRec.Result().Cookies())
	}

	// Replay same ticket must fail!
	replayReq := httptest.NewRequest(http.MethodGet, "/auth/callback?ticket="+url.QueryEscape(ticket)+"&state=test-state-1", nil)
	replayReq.AddCookie(stateCookie)
	replayRec := httptest.NewRecorder()
	srv.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected replayed ticket 401, got %d", replayRec.Code)
	}

	// 4. Create API key via portal with daily cap = 15 credits & RPM = 4.
	createReq := httptest.NewRequest(http.MethodPost, "/portal-api/tokens", strings.NewReader(`{"name":"Cursor测试","dailyCredits":15,"rpmLimit":4}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.AddCookie(sessionCookie)
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create token status=%d body=%s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Token  string      `json:"token"`
		Record TokenRecord `json:"record"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil || !strings.HasPrefix(created.Token, "hb_mcp_") {
		t.Fatalf("unexpected token response: %s", createRec.Body.String())
	}

	// 5. MCP initialize & tools/list.
	initRec := callMCP(t, srv, created.Token, map[string]any{"jsonrpc": "2.0", "id": 1, "method": "initialize"})
	if initRec.Code != http.StatusOK || !strings.Contains(initRec.Body.String(), "huabu-app-mcp") || strings.Contains(initRec.Body.String(), "影策") {
		t.Fatalf("initialize failed: %s", initRec.Body.String())
	}
	listRec := callMCP(t, srv, created.Token, map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list"})
	for _, toolName := range []string{"generate_video", "list_references", "list_dramas", "get_drama_summary", "list_drama_cast", "get_drama_episode", "create_drama_project", "update_drama_shot", "update_drama_segment_prompt", "generate_drama_segments"} {
		if listRec.Code != http.StatusOK || !strings.Contains(listRec.Body.String(), toolName) {
			t.Fatalf("tools/list missing %q: %s", toolName, listRec.Body.String())
		}
	}

	// 6. Call generate_image (10 credits <= 15 cap -> succeeds).
	gen1 := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "赛博朋克猫", "model": "flux-pro"}},
	})
	if !strings.Contains(gen1.Body.String(), "task-image-1") || !strings.Contains(gen1.Body.String(), `"isError":false`) {
		t.Fatalf("generate_image 1 failed: %s", gen1.Body.String())
	}

	// 7. Call get_task_status -> returns m.huabu.app URL.
	statusRec := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{"name": "get_task_status", "arguments": map[string]any{"taskId": "task-image-1"}},
	})
	if !strings.Contains(statusRec.Body.String(), "https://m.huabu.app/out/1.png") {
		t.Fatalf("get_task_status failed: %s", statusRec.Body.String())
	}

	// 8. Second generate_image (spent 10 < 15 -> allowed, brings spent to 20 >= 15).
	gen2 := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "第二张"}},
	})
	if !strings.Contains(gen2.Body.String(), `"isError":false`) {
		t.Fatalf("generate_image 2 failed: %s", gen2.Body.String())
	}

	// 9. Third generate_image must hit daily credit budget guard!
	gen3 := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "超限测试"}},
	})
	if !strings.Contains(gen3.Body.String(), "每日积分上限") || !strings.Contains(gen3.Body.String(), `"isError":true`) {
		t.Fatalf("expected budget guard block, got: %s", gen3.Body.String())
	}

	// 10. Fifth tool call within 1 minute hits RPM=4 rate limit!
	rpmRec := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{"name": "list_models", "arguments": map[string]any{}},
	})
	if !strings.Contains(rpmRec.Body.String(), "频率限制") {
		t.Fatalf("expected RPM limit, got: %s", rpmRec.Body.String())
	}

	// 11. Revoke key and verify immediate rejection.
	delReq := httptest.NewRequest(http.MethodDelete, "/portal-api/tokens/"+created.Record.ID, nil)
	delReq.AddCookie(sessionCookie)
	delRec := httptest.NewRecorder()
	srv.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("revoke failed: %d", delRec.Code)
	}
	afterRevoke := callMCP(t, srv, created.Token, map[string]any{"jsonrpc": "2.0", "id": 8, "method": "ping"})
	if afterRevoke.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 after revoke, got %d", afterRevoke.Code)
	}

	// 12. Dedicated short-drama tool suite via internal portal token.
	dramaTokReq := httptest.NewRequest(http.MethodPost, "/internal/portal/tokens", strings.NewReader(`{"name":"短剧测试","dailyCredits":100,"rpmLimit":30}`))
	dramaTokReq.Header.Set("Content-Type", "application/json")
	dramaTokReq.Header.Set("X-MCP-Bridge-Secret", secret)
	dramaTokReq.Header.Set("X-MCP-User-ID", "usr-1")
	dramaTokRec := httptest.NewRecorder()
	srv.ServeHTTP(dramaTokRec, dramaTokReq)
	if dramaTokRec.Code != http.StatusCreated {
		t.Fatalf("create drama test token failed: %d %s", dramaTokRec.Code, dramaTokRec.Body.String())
	}
	var dramaTok struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(dramaTokRec.Body.Bytes(), &dramaTok)

	for _, tc := range []struct {
		tool string
		args map[string]any
		want string
	}{
		{"list_dramas", map[string]any{"query": "雨夜"}, "drama-1"},
		{"get_drama_summary", map[string]any{"projectId": "drama-1"}, "ep-1"},
		{"list_drama_cast", map[string]any{"projectId": "drama-1"}, "林宇"},
		{"get_drama_episode", map[string]any{"projectId": "drama-1", "episodeId": "ep-1"}, "shot-1"},
		{"create_drama_project", map[string]any{"name": "新短剧", "sourceText": "第一幕：雨夜客栈。"}, "drama-new-1"},
		{"update_drama_shot", map[string]any{"projectId": "drama-1", "shotId": "shot-1", "action": "缓推特写拔剑"}, "缓推特写拔剑"},
		{"update_drama_segment_prompt", map[string]any{"projectId": "drama-1", "episodeId": "ep-1", "segmentIndex": 0, "videoPrompt": "古风电影感慢动作"}, "segmentIndex"},
		{"generate_drama_segments", map[string]any{"projectId": "drama-1", "episodeId": "ep-1", "segments": []int{0}, "action": "video"}, "queued"},
		{"generate_drama_segments", map[string]any{"projectId": "drama-1", "episodeId": "ep-1", "segments": []int{0}, "action": "prompts"}, "queued"},
	} {
		r := callMCP(t, srv, dramaTok.Token, map[string]any{
			"jsonrpc": "2.0", "id": 99, "method": "tools/call",
			"params": map[string]any{"name": tc.tool, "arguments": tc.args},
		})
		if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), `"isError":false`) || !strings.Contains(r.Body.String(), tc.want) {
			t.Fatalf("drama tool %s failed: status=%d body=%s", tc.tool, r.Code, r.Body.String())
		}
	}
}

func TestOAuth21PKCEDynamicRegistrationAndTokenFlow(t *testing.T) {
	srv, _, secret := newTestMCPServer(t)

	// 1. Dynamic client registration (RFC 7591).
	regRec := httptest.NewRecorder()
	srv.ServeHTTP(regRec, httptest.NewRequest(http.MethodPost, "/oauth/register", strings.NewReader(`{"client_name":"Claude Code","redirect_uris":["http://127.0.0.1:41234/callback"]}`)))
	if regRec.Code != http.StatusCreated {
		t.Fatalf("register failed: %d %s", regRec.Code, regRec.Body.String())
	}
	var client struct {
		ClientID string `json:"client_id"`
	}
	_ = json.Unmarshal(regRec.Body.Bytes(), &client)
	if !strings.HasPrefix(client.ClientID, "hb_") {
		t.Fatalf("bad client_id: %q", client.ClientID)
	}

	// 2. Establish user session via SSO callback (with valid anti-CSRF state cookie).
	ticket := signTestTicket(t, secret, TicketPayload{
		UserID: "usr-oauth", Username: "oauthuser", DisplayName: "OAuth用户",
		ExpiresAt: time.Now().UTC().Add(time.Minute).Unix(), Nonce: "nonce-oauth-1",
	})
	oauthStateCookie := &http.Cookie{Name: "huabu_mcp_login_state", Value: "oauth-st-1|" + base64.RawURLEncoding.EncodeToString([]byte("/"))}
	cbReq := httptest.NewRequest(http.MethodGet, "/auth/callback?ticket="+url.QueryEscape(ticket)+"&state=oauth-st-1", nil)
	cbReq.AddCookie(oauthStateCookie)
	cbRec := httptest.NewRecorder()
	srv.ServeHTTP(cbRec, cbReq)
	var sessCookie *http.Cookie
	for _, c := range cbRec.Result().Cookies() {
		if c.Name == mcpSessionCookieName {
			sessCookie = c
		}
	}
	if sessCookie == nil {
		t.Fatalf("missing %s cookie in %+v", mcpSessionCookieName, cbRec.Result().Cookies())
	}

	// 3. PKCE S256 challenge.
	verifier := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFGHIJKLMN"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	authQuery := url.Values{
		"client_id":             {client.ClientID},
		"redirect_uri":          {"http://127.0.0.1:41234/callback"},
		"response_type":         {"code"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {"st-99"},
	}
	getConsentReq := httptest.NewRequest(http.MethodGet, "/oauth/authorize?"+authQuery.Encode(), nil)
	getConsentReq.AddCookie(sessCookie)
	getConsentRec := httptest.NewRecorder()
	srv.ServeHTTP(getConsentRec, getConsentReq)
	if getConsentRec.Code != http.StatusOK || !strings.Contains(getConsentRec.Body.String(), "Claude Code") {
		t.Fatalf("consent page failed: %d", getConsentRec.Code)
	}
	var csrfCookie *http.Cookie
	for _, c := range getConsentRec.Result().Cookies() {
		if c.Name == "huabu_mcp_oauth_csrf" {
			csrfCookie = c
		}
	}
	if csrfCookie == nil {
		t.Fatal("missing oauth csrf cookie")
	}

	// 4. Approve consent -> redirect with code.
	form := url.Values{
		"csrf":           {csrfCookie.Value},
		"client_id":      {client.ClientID},
		"redirect_uri":   {"http://127.0.0.1:41234/callback"},
		"code_challenge": {challenge},
		"state":          {"st-99"},
		"scope":          {"mcp"},
		"daily_credits":  {"100"},
		"rpm_limit":      {"15"},
		"decision":       {"approve"},
	}
	postReq := httptest.NewRequest(http.MethodPost, "/oauth/authorize", strings.NewReader(form.Encode()))
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	postReq.AddCookie(sessCookie)
	postReq.AddCookie(csrfCookie)
	postRec := httptest.NewRecorder()
	srv.ServeHTTP(postRec, postReq)
	if postRec.Code != http.StatusFound {
		t.Fatalf("approve redirect failed: %d %s", postRec.Code, postRec.Body.String())
	}
	loc, err := url.Parse(postRec.Header().Get("Location"))
	if err != nil || loc.Query().Get("state") != "st-99" || loc.Query().Get("code") == "" {
		t.Fatalf("bad redirect location: %q", postRec.Header().Get("Location"))
	}

	// 5. Exchange code + PKCE verifier for access token.
	tokForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {loc.Query().Get("code")},
		"client_id":     {client.ClientID},
		"redirect_uri":  {"http://127.0.0.1:41234/callback"},
		"code_verifier": {verifier},
	}
	tokReq := httptest.NewRequest(http.MethodPost, "/oauth/token", strings.NewReader(tokForm.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokRec := httptest.NewRecorder()
	srv.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != http.StatusOK {
		t.Fatalf("token exchange failed: %d %s", tokRec.Code, tokRec.Body.String())
	}
	var tokResp struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	_ = json.Unmarshal(tokRec.Body.Bytes(), &tokResp)
	if !strings.HasPrefix(tokResp.AccessToken, "hb_oauth_") || tokResp.TokenType != "Bearer" {
		t.Fatalf("unexpected oauth token: %+v", tokResp)
	}

	// 6. Use OAuth token to call get_account_status over MCP!
	mcpRec := callMCP(t, srv, tokResp.AccessToken, map[string]any{
		"jsonrpc": "2.0", "id": 10, "method": "tools/call",
		"params": map[string]any{"name": "get_account_status", "arguments": map[string]any{}},
	})
	if mcpRec.Code != http.StatusOK || !strings.Contains(mcpRec.Body.String(), "500") {
		t.Fatalf("oauth mcp call failed: %d %s", mcpRec.Code, mcpRec.Body.String())
	}
}

func TestMCPTokenEditingAndValidation(t *testing.T) {
	srv, _, secret := newTestMCPServer(t)

	// 1. Create a token with tight daily limit (10 credits) & RPM = 5.
	createReq := httptest.NewRequest(http.MethodPost, "/internal/portal/tokens", strings.NewReader(`{"name":"Trae 初始名","dailyCredits":10,"rpmLimit":5}`))
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("X-MCP-Bridge-Secret", secret)
	createReq.Header.Set("X-MCP-User-ID", "usr-edit")
	createRec := httptest.NewRecorder()
	srv.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", createRec.Code, createRec.Body.String())
	}
	var created struct {
		Token  string      `json:"token"`
		Record TokenRecord `json:"record"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}

	// 2. Spend 10 credits -> next generate_image is blocked by the 10-credit daily cap.
	first := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "第一张"}},
	})
	if !strings.Contains(first.Body.String(), `"isError":false`) {
		t.Fatalf("first image failed: %s", first.Body.String())
	}
	blocked := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "超限图"}},
	})
	if !strings.Contains(blocked.Body.String(), "每日积分上限") {
		t.Fatalf("expected budget cap before edit, got: %s", blocked.Body.String())
	}

	// 3. Edit name, raise dailyCredits to 50 and rpmLimit to 30 via PATCH.
	patch := func(userID, tokenID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/internal/portal/tokens/"+tokenID, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-MCP-Bridge-Secret", secret)
		req.Header.Set("X-MCP-User-ID", userID)
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, req)
		return rec
	}

	okRec := patch("usr-edit", created.Record.ID, `{"name":"Trae 生产密钥","dailyCredits":50,"rpmLimit":30}`)
	if okRec.Code != http.StatusOK {
		t.Fatalf("patch failed: %d %s", okRec.Code, okRec.Body.String())
	}
	var patched struct {
		Updated bool        `json:"updated"`
		Record  TokenRecord `json:"record"`
	}
	if err := json.Unmarshal(okRec.Body.Bytes(), &patched); err != nil {
		t.Fatal(err)
	}
	if !patched.Updated || patched.Record.Name != "Trae 生产密钥" || patched.Record.DailyLimitCredits != "50" || patched.Record.RPMLimit != 30 {
		t.Fatalf("unexpected patched record: %+v", patched)
	}

	// 4. Same plaintext token immediately succeeds after raising daily limit!
	afterRaise := callMCP(t, srv, created.Token, map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "generate_image", "arguments": map[string]any{"prompt": "提额后"}},
	})
	if !strings.Contains(afterRaise.Body.String(), `"isError":false`) {
		t.Fatalf("expected success after raising cap, got: %s", afterRaise.Body.String())
	}

	// 5. Setting dailyCredits to 0 switches to unlimited cleanly.
	unlimRec := patch("usr-edit", created.Record.ID, `{"dailyCredits":0}`)
	if unlimRec.Code != http.StatusOK || !strings.Contains(unlimRec.Body.String(), `"dailyLimitMicrocredits":0`) {
		t.Fatalf("unlimited patch failed: %d %s", unlimRec.Code, unlimRec.Body.String())
	}

	// 6. Validation errors & ownership / revoked guards.
	for _, badBody := range []string{
		`{}`,
		`{"name":"   "}`,
		`{"dailyCredits":-5}`,
		`{"rpmLimit":0}`,
		`{"rpmLimit":121}`,
	} {
		r := patch("usr-edit", created.Record.ID, badBody)
		if r.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 for %s, got %d %s", badBody, r.Code, r.Body.String())
		}
	}
	if r := patch("usr-other", created.Record.ID, `{"name":"越权修改"}`); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for cross-user patch, got %d", r.Code)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/internal/portal/tokens/"+created.Record.ID, nil)
	delReq.Header.Set("X-MCP-Bridge-Secret", secret)
	delReq.Header.Set("X-MCP-User-ID", "usr-edit")
	delRec := httptest.NewRecorder()
	srv.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("revoke failed: %d", delRec.Code)
	}
	if r := patch("usr-edit", created.Record.ID, `{"name":"已吊销修改"}`); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for revoked token patch, got %d", r.Code)
	}
}
