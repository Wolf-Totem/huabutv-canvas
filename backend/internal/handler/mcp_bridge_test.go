package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"huabutv/backend/internal/service"

	"github.com/gin-gonic/gin"
)

func TestMCPBridgeDormantAndSecurityBoundaries(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCanvasAPI(router.Group("/api"), &service.Service{})

	// 1. Dormant when secret is unset.
	t.Setenv("CANVAS_MCP_BRIDGE_SECRET", "")
	t.Setenv("CANVAS_MCP_PUBLIC_BASE_URL", "")
	for _, path := range []string{"/api/mcp-bridge/authorize", "/api/internal/mcp-bridge/account", "/api/internal/mcp-bridge/dramas", "/api/mcp-portal/me"} {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s dormant status = %d, want 404", path, rec.Code)
		}
	}

	// 2. Enabled: enforce strict redirect allowlist, secret check, and reject X-Forwarded-For.
	secret := "test-mcp-bridge-secret-0123456789"
	t.Setenv("CANVAS_MCP_BRIDGE_SECRET", secret)
	t.Setenv("CANVAS_MCP_PUBLIC_BASE_URL", "https://mcp.huabu.app")

	// Reject open redirect to untrusted domain.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp-bridge/authorize?redirect=https://evil.example/auth/callback", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("evil redirect status = %d, want 400", rec.Code)
	}

	// Unauthenticated user with valid redirect goes to /login?next=...
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp-bridge/authorize?redirect=https://mcp.huabu.app/auth/callback&state=abc", nil))
	if rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
		t.Fatalf("unauthenticated authorize status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}

	// Sub-path mounted MCP base URL also validates exact callback path.
	t.Setenv("CANVAS_MCP_PUBLIC_BASE_URL", "https://app.huabutv.com/mcp-service")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp-bridge/authorize?redirect=https://app.huabutv.com/mcp-service/auth/callback&state=sub", nil))
	if rec.Code != http.StatusFound || !strings.HasPrefix(rec.Header().Get("Location"), "/login?next=") {
		t.Fatalf("sub-path authorize status=%d loc=%q", rec.Code, rec.Header().Get("Location"))
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp-bridge/authorize?redirect=https://app.huabutv.com/auth/callback&state=sub", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("sub-path wrong callback status=%d, want 400", rec.Code)
	}
	t.Setenv("CANVAS_MCP_PUBLIC_BASE_URL", "https://mcp.huabu.app")

	// Missing secret -> 401.
	req := httptest.NewRequest(http.MethodGet, "/api/internal/mcp-bridge/account", nil)
	req.Header.Set("X-MCP-User-ID", "u-1")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing secret status = %d, want 401", rec.Code)
	}

	// Forwarded public proxy header -> 403.
	req = httptest.NewRequest(http.MethodGet, "/api/internal/mcp-bridge/account", nil)
	req.Header.Set("X-MCP-Bridge-Secret", secret)
	req.Header.Set("X-MCP-User-ID", "u-1")
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("forwarded internal call status = %d, want 403", rec.Code)
	}

	// Missing user ID -> 400.
	req = httptest.NewRequest(http.MethodGet, "/api/internal/mcp-bridge/account", nil)
	req.Header.Set("X-MCP-Bridge-Secret", secret)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing user id status = %d, want 400", rec.Code)
	}

	// Embedded portal routes require logged-in main-site session & reject invalid token IDs.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mcp-portal/me", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated mcp-portal/me status = %d, want 401", rec.Code)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/mcp-portal/tokens/bad..id", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid token id status = %d, want 400", rec.Code)
	}
}
