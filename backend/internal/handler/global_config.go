package handler

import (
	"net/http"
	"strings"

	"huabutv/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterGlobalConfigRoutes 注册全站唯一聚合配置入口（带 ETag / 304 协商缓存）。
// 既有零散公开配置接口全部保持兼容，前端统一改由本接口一次性拉取。
func RegisterGlobalConfigRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/v1/config/bootstrap", func(c *gin.Context) {
		bootstrap, err := svc.GlobalConfigBootstrap()
		if err != nil {
			failService(c, err)
			return
		}
		etag := `"` + bootstrap.Revision + `"`
		c.Header("ETag", etag)
		c.Header("Cache-Control", "no-cache")
		if ifNoneMatchMatches(c.GetHeader("If-None-Match"), etag) {
			c.Status(http.StatusNotModified)
			return
		}
		ok(c, bootstrap)
	})
}

func ifNoneMatchMatches(headerVal string, etag string) bool {
	headerVal = strings.TrimSpace(headerVal)
	if headerVal == "" {
		return false
	}
	if headerVal == "*" {
		return true
	}
	for _, candidate := range strings.Split(headerVal, ",") {
		c := strings.TrimSpace(candidate)
		c = strings.TrimPrefix(c, "W/")
		if c == etag {
			return true
		}
	}
	return false
}
