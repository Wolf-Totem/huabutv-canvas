package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/auth"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/billing"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/canvas"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/extension"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/httpapi"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/outbound"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/protocol"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/storage"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/task"
	"github.com/gin-gonic/gin"
)

func setupTestServer(t *testing.T) (*gin.Engine, *outbound.Manager, func()) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	crypto, err := kernel.LoadOrCreateCrypto(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := database.Open(database.Options{Driver: "sqlite", DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	ob := outbound.NewManager(nil)
	cfg := configcenter.New(db, crypto, "https://app.huabutv.com")
	ob.SetUserAgentResolver(cfg.OutboundUserAgent)

	worker := kernel.NewSafeWorker()
	limiter := auth.NewRateLimiter(nil)
	authSvc := auth.NewService(db, cfg, limiter)
	billSvc := billing.NewService(db, cfg)
	authSvc.SetSignupHook(func(ctx context.Context, userID string, bonus int64) {
		_, _ = billSvc.Grant(ctx, userID, bonus, "signup_bonus", userID, "signup bonus")
	})
	storeSvc := storage.NewService(db, cfg, ob, dir)
	protoEng := protocol.NewEngine(db, ob)
	canvasSvc := canvas.NewService(db)
	extSvc := extension.NewService(db, crypto)
	extSvc.SetChangeHook(cfg.Invalidate)
	taskSvc := task.NewService(db, crypto, cfg, billSvc, storeSvc, protoEng, worker)

	if err := protoEng.EnsureBuiltins(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := extSvc.EnsureBuiltinDemo(context.Background()); err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	_ = r.SetTrustedProxies([]string{"127.0.0.1"})
	httpapi.Register(r, &httpapi.Services{
		Config:         cfg,
		Auth:           authSvc,
		Billing:        billSvc,
		Storage:        storeSvc,
		Protocol:       protoEng,
		Task:           taskSvc,
		Canvas:         canvasSvc,
		Extension:      extSvc,
		InternalSecret: "super-secret-internal-key-2026",
	})
	return r, ob, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = worker.Shutdown(ctx)
		_ = db.Close()
	}
}

func TestSecurityAndGlobalConfigAndExtensions(t *testing.T) {
	r, ob, cleanup := setupTestServer(t)
	defer cleanup()

	// 1. SSRF must block Alibaba Cloud metadata 100.100.100.200, loopback, and 0.0.0.0/8.
	for _, badURL := range []string{
		"http://100.100.100.200/latest/meta-data/",
		"http://127.0.0.1:8080/secret",
		"http://0.1.2.3/test",
		"http://169.254.169.254/latest/meta-data/",
	} {
		if _, err := ob.ValidateURL(context.Background(), badURL); err == nil {
			t.Fatalf("expected SSRF block for %s", badURL)
		}
	}

	// 2. Template interpolation must be single-pass (no infinite loop on self-reference) and block '..'.
	out := outbound.InterpolateString("/v1/{{prompt}}/run", func(k string) string { return "{{prompt}}/../admin" }, true)
	if out == "" {
		t.Fatal("expected escaped output")
	}
	if err := outbound.ValidateRelativePath("/v1/../secret"); err == nil {
		t.Fatal("expected traversal rejection")
	}

	// 3. Guest bootstrap returns dynamic User-Agent with homepage + ETag 304.
	w1 := httptest.NewRecorder()
	r.ServeHTTP(w1, httptest.NewRequest(http.MethodGet, "/api/v1/config/bootstrap", nil))
	if w1.Code != http.StatusOK {
		t.Fatalf("bootstrap status=%d body=%s", w1.Code, w1.Body.String())
	}
	etag := w1.Header().Get("ETag")
	if etag == "" {
		t.Fatal("missing ETag header")
	}
	var bootEnv struct {
		Code int `json:"code"`
		Data struct {
			OutboundUserAgent string `json:"outboundUserAgent"`
			Extensions        struct {
				WorkspaceNav []extension.NavEntry `json:"workspaceNav"`
			} `json:"extensions"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w1.Body.Bytes(), &bootEnv); err != nil {
		t.Fatal(err)
	}
	if bootEnv.Data.OutboundUserAgent != "huabutv-canvas/1.0 (+https://app.huabutv.com)" {
		t.Fatalf("unexpected UA: %q", bootEnv.Data.OutboundUserAgent)
	}
	if len(bootEnv.Data.Extensions.WorkspaceNav) == 0 {
		t.Fatal("expected builtin SDUI demo extension in bootstrap nav")
	}

	req304 := httptest.NewRequest(http.MethodGet, "/api/v1/config/bootstrap", nil)
	req304.Header.Set("If-None-Match", etag)
	w304 := httptest.NewRecorder()
	r.ServeHTTP(w304, req304)
	if w304.Code != http.StatusNotModified {
		t.Fatalf("expected 304, got %d", w304.Code)
	}

	// 4. First registered user becomes admin & receives signup credits.
	regBody := `{"username":"founder","displayName":"老兄","password":"Password123!"}`
	wReg := httptest.NewRecorder()
	r.ServeHTTP(wReg, httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(regBody)))
	if wReg.Code != http.StatusOK {
		t.Fatalf("register failed: %d %s", wReg.Code, wReg.Body.String())
	}
	cookies := wReg.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("missing session cookie")
	}

	// 5. Admin updates brand appearance via unified /api/v1/admin/config/appearance -> UA updates dynamically.
	wUpd := httptest.NewRecorder()
	reqUpd := httptest.NewRequest(http.MethodPut, "/api/v1/admin/config/appearance", bytes.NewBufferString(`{"brandName":"花布开源","brandSlug":"huabutv-open","homepageUrl":"https://app.huabutv.com"}`))
	reqUpd.AddCookie(cookies[0])
	r.ServeHTTP(wUpd, reqUpd)
	if wUpd.Code != http.StatusOK {
		t.Fatalf("config update failed: %d %s", wUpd.Code, wUpd.Body.String())
	}
	if got := ob.UserAgent(); got != "huabutv-open/1.0 (+https://app.huabutv.com)" {
		t.Fatalf("expected updated dynamic UA, got %q", got)
	}

	// 6. Canvas CRUD + optimistic lock revision conflict check.
	wCvs := httptest.NewRecorder()
	reqCvs := httptest.NewRequest(http.MethodPost, "/api/v1/canvases", bytes.NewBufferString(`{"title":"测试画布"}`))
	reqCvs.AddCookie(cookies[0])
	r.ServeHTTP(wCvs, reqCvs)
	if wCvs.Code != http.StatusOK {
		t.Fatalf("canvas create failed: %d %s", wCvs.Code, wCvs.Body.String())
	}
	var cvsEnv struct {
		Data canvas.Project `json:"data"`
	}
	_ = json.Unmarshal(wCvs.Body.Bytes(), &cvsEnv)

	wConflict := httptest.NewRecorder()
	reqConflict := httptest.NewRequest(http.MethodPut, "/api/v1/canvases/"+cvsEnv.Data.ID, bytes.NewBufferString(`{"expectedRevision":99,"snapshot":{"nodes":[]}}`))
	reqConflict.AddCookie(cookies[0])
	r.ServeHTTP(wConflict, reqConflict)
	if wConflict.Code != http.StatusConflict {
		t.Fatalf("expected 409 revision conflict, got %d", wConflict.Code)
	}

	// 7. X-Forwarded-For spoofing cannot bypass per-account login brute-force protection.
	for i := 0; i < 10; i++ {
		reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"founder","password":"wrong"}`))
		reqBad.Header.Set("X-Forwarded-For", "1.2.3."+string(rune('1'+i)))
		wb := httptest.NewRecorder()
		r.ServeHTTP(wb, reqBad)
	}
	reqBlocked := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"username":"founder","password":"Password123!"}`))
	reqBlocked.Header.Set("X-Forwarded-For", "9.9.9.9")
	wBlk := httptest.NewRecorder()
	r.ServeHTTP(wBlk, reqBlocked)
	if wBlk.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 per-account rate limit despite XFF rotation, got %d", wBlk.Code)
	}

	// 8. Internal kernel bus rejects external proxied requests with 404.
	reqExtInt := httptest.NewRequest(http.MethodGet, "/api/v1/internal/kernel/v1/users/u1/account", nil)
	reqExtInt.Header.Set("X-Forwarded-For", "8.8.8.8")
	reqExtInt.Header.Set("X-Kernel-Internal-Secret", "super-secret-internal-key-2026")
	wInt := httptest.NewRecorder()
	r.ServeHTTP(wInt, reqExtInt)
	if wInt.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on proxied internal call, got %d", wInt.Code)
	}

	// 9. Sidecar extension proxy forwards HMAC-signed user identity.
	var gotExtHeader, gotSig string
	sidecar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		gotExtHeader = req.Header.Get("X-Kernel-Ext-ID")
		gotSig = req.Header.Get("X-Kernel-Signature")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer sidecar.Close()

	extPayload := `{"id":"demo-sidecar","name":"Demo Sidecar","kind":"sidecar","baseUrl":"` + sidecar.URL + `","secret":"ext-hmac-secret","enabled":true}`
	wExtReg := httptest.NewRecorder()
	reqExtReg := httptest.NewRequest(http.MethodPost, "/api/v1/admin/extensions", bytes.NewBufferString(extPayload))
	reqExtReg.AddCookie(cookies[0])
	r.ServeHTTP(wExtReg, reqExtReg)
	if wExtReg.Code != http.StatusOK {
		t.Fatalf("register sidecar failed: %d %s", wExtReg.Code, wExtReg.Body.String())
	}

	wProxy := httptest.NewRecorder()
	reqProxy := httptest.NewRequest(http.MethodGet, "/api/v1/ext/demo-sidecar/proxy/hello", nil)
	reqProxy.AddCookie(cookies[0])
	r.ServeHTTP(wProxy, reqProxy)
	if wProxy.Code != http.StatusOK || gotExtHeader != "demo-sidecar" || gotSig == "" {
		t.Fatalf("sidecar proxy failed: code=%d ext=%q sig=%q", wProxy.Code, gotExtHeader, gotSig)
	}
}
