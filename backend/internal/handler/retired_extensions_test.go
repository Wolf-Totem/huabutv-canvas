package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"huabutv/backend/internal/service"
)

func TestRetiredExtensionsAreUnreachableAndHostRoutesRemain(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	RegisterCanvasAPI(router.Group("/api"), &service.Service{})
	wanted := map[string]bool{
		"POST /api/tasks":                false,
		"POST /api/workbench/tasks":      false,
		"POST /api/ai/models":            false,
		"GET /api/admin/settings/oss/r2": false,
		"GET /api/dramas":                false,
		"GET /api/agent/runs/:id":        false,
		"POST /api/payments/orders":      false,
	}
	for _, route := range router.Routes() {
		for _, retired := range []string{"/model-sync", "/image-batches", "/storyboard-direct", "/agent-site", "/agent-apply", "/agent-withdrawals"} {
			if strings.Contains(route.Path, retired) {
				t.Fatalf("retired extension still registered: %s %s", route.Method, route.Path)
			}
		}
		key := route.Method + " " + route.Path
		if _, exists := wanted[key]; exists {
			wanted[key] = true
		}
	}
	for route, found := range wanted {
		if !found {
			t.Errorf("unrelated host route missing: %s", route)
		}
	}
	for _, path := range []string{"/api/admin/channels/example/model-sync/preview", "/api/admin/channels/example/model-sync/apply", "/api/image-batches", "/api/workbench/image-batches", "/api/image-batches/example/cancel"} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`)))
		if response.Code != http.StatusNotFound {
			t.Errorf("%s: want 404, got %d", path, response.Code)
		}
	}
}
