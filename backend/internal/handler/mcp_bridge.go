package handler

import (
	"bytes"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"huabutv/backend/internal/service"

	"github.com/gin-gonic/gin"
)

const (
	mcpBridgeSecretHeader = "X-MCP-Bridge-Secret"
	mcpBridgeUserIDHeader = "X-MCP-User-ID"
)

var (
	mcpPortalTokenIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,80}$`)
	mcpPortalClient    = &http.Client{
		Transport: &http.Transport{
			Proxy:               nil,
			MaxIdleConns:        16,
			MaxIdleConnsPerHost: 8,
			IdleConnTimeout:     60 * time.Second,
		},
		Timeout: 15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
)

// RegisterMCPBridgeRoutes 挂载供独立隔离程序 huabu-mcp（mcp.huabu.app）使用的极薄桥接口。
// 未配置 CANVAS_MCP_BRIDGE_SECRET 时全部返回 404，不影响未启用该扩展的部署。
func RegisterMCPBridgeRoutes(r *gin.RouterGroup, svc *service.Service) {
	// 1. 浏览器 SSO 一次性换票入口：验证画布 APP 现有登录态（兼容邮箱、微信扫码、Linux.do），
	//    签发 60 秒一次性票据并仅回跳到已配置的 mcp.huabu.app 回调地址。
	r.GET("/mcp-bridge/authorize", func(c *gin.Context) {
		secret, publicBase, enabled := mcpBridgeConfig()
		if !enabled || publicBase == "" {
			fail(c, http.StatusNotFound, errors.New("外部 MCP 扩展未启用"))
			return
		}
		targetURL, err := validatedMCPCallbackURL(c.Query("redirect"), publicBase)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		user, err := currentUser(c, svc)
		if err != nil {
			nextURL := "/api/mcp-bridge/authorize"
			if rawQuery := c.Request.URL.RawQuery; rawQuery != "" {
				nextURL += "?" + rawQuery
			}
			c.Redirect(http.StatusFound, "/login?next="+url.QueryEscape(nextURL))
			return
		}
		ticket, err := service.MCPBridgeSignTicket(user, secret, time.Now().UTC())
		if err != nil {
			failService(c, err)
			return
		}
		q := targetURL.Query()
		q.Set("ticket", ticket)
		if state := strings.TrimSpace(c.Query("state")); state != "" && len(state) <= 256 {
			q.Set("state", state)
		}
		targetURL.RawQuery = q.Encode()
		c.Header("Cache-Control", "no-store")
		c.Redirect(http.StatusFound, targetURL.String())
	})

	// 2. Docker 内网专用业务桥接路由：仅接受携带内部共享密钥且未经过公网代理的调用。
	internal := r.Group("/internal/mcp-bridge", requireMCPBridgeAuth())
	internal.GET("/account", func(c *gin.Context) {
		view, err := svc.MCPBridgeAccount(c.GetHeader(mcpBridgeUserIDHeader))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	internal.GET("/models", func(c *gin.Context) {
		view, err := svc.MCPBridgeModels(c.GetHeader(mcpBridgeUserIDHeader), c.Query("capability"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	internal.POST("/tasks", func(c *gin.Context) {
		userID := strings.TrimSpace(c.GetHeader(mcpBridgeUserIDHeader))
		policy, available := loadRuntimePolicy(c, svc)
		if !available || !enforceRateLimit(c, "tasks:"+userID, policy.Request.TaskCreatePerMinute, time.Minute) {
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
		var req service.MCPBridgeTaskRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		view, err := svc.MCPBridgeCreateTask(userID, req, TraceID(c), RequestID(c))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	internal.GET("/tasks", func(c *gin.Context) {
		limit, err := parsePositiveQueryInt(c.Query("limit"), 20)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		items, err := svc.MCPBridgeTasks(c.GetHeader(mcpBridgeUserIDHeader), c.Query("kind"), c.Query("activeOnly") == "true", limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"tasks": items})
	})
	internal.GET("/tasks/:id", func(c *gin.Context) {
		view, err := svc.MCPBridgeTask(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	internal.GET("/references", func(c *gin.Context) {
		page, pageSize, err := parsePaginationQuery(c, 20)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		view, err := svc.MCPBridgeReferences(c.GetHeader(mcpBridgeUserIDHeader), c.Query("kind"), c.Query("q"), page, pageSize)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})

	// 短剧制作桥接路由：统一先校验账号未封禁且短剧功能已开启，再复用原版短剧服务，零改数据库结构。
	dramas := internal.Group("/dramas", func(c *gin.Context) {
		if err := svc.MCPBridgeRequireShortDrama(c.GetHeader(mcpBridgeUserIDHeader)); err != nil {
			failService(c, err)
			c.Abort()
			return
		}
		c.Next()
	})
	dramas.GET("", func(c *gin.Context) {
		page, err := parsePositiveQueryInt(c.Query("page"), 1)
		if err != nil {
			fail(c, http.StatusBadRequest, service.BadAuthRequest("页码无效"))
			return
		}
		pageSize, err := parsePositiveQueryInt(c.Query("pageSize"), 20)
		if err != nil || pageSize > 50 {
			fail(c, http.StatusBadRequest, service.BadAuthRequest("每页数量无效（1-50）"))
			return
		}
		view, err := svc.ListDramas(c.GetHeader(mcpBridgeUserIDHeader), service.DramaListRequest{
			Page:     page,
			PageSize: pageSize,
			Query:    c.Query("q"),
			Status:   c.Query("status"),
		})
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	dramas.POST("", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<20)
		var req service.MCPBridgeCreateDramaRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		view, err := svc.MCPBridgeCreateDrama(c.GetHeader(mcpBridgeUserIDHeader), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	dramas.GET("/:id", func(c *gin.Context) {
		view, err := svc.DramaSummary(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	dramas.GET("/:id/cast", func(c *gin.Context) {
		casts, err := svc.DramaCasts(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"cast": casts})
	})
	dramas.GET("/:id/episodes/:episodeId", func(c *gin.Context) {
		view, err := svc.DramaEpisodeDetail(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"), c.Param("episodeId"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	dramas.PATCH("/:id/shots/:shotId", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req service.UpdateDramaShotRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		shot, err := svc.UpdateDramaShot(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"), c.Param("shotId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"shot": shot})
	})
	dramas.PATCH("/:id/episodes/:episodeId/segments/:index", func(c *gin.Context) {
		index, err := strconv.Atoi(c.Param("index"))
		if err != nil || index < 0 {
			fail(c, http.StatusBadRequest, service.BadAuthRequest("剧情段序号无效"))
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		var req service.UpdateDramaSegmentRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		if err := svc.UpdateDramaSegment(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"), c.Param("episodeId"), index, req); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"saved": true, "segmentIndex": index})
	})
	dramas.POST("/:id/episodes/:episodeId/segments/generate", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req service.GenerateDramaSegmentsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		view, err := svc.GenerateDramaSegments(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"), c.Param("episodeId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})
	dramas.POST("/:id/episodes/:episodeId/segments/prompts", func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
		var req service.GenerateDramaSegmentsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		view, err := svc.RequestDramaSegmentPrompts(c.GetHeader(mcpBridgeUserIDHeader), c.Param("id"), c.Param("episodeId"), req)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, view)
	})

	// 3. 画布工作台内嵌「三方智能体mcp」页面接口：直接复用画布登录态（无需二次登录），
	//    经 Docker 内网安全代理到独立隔离的 huabu-mcp 容器（密钥与限额数据仍完全隔离在 huabu-mcp SQLite 中）。
	portal := r.Group("/mcp-portal")
	portal.GET("/me", func(c *gin.Context) {
		proxyMCPPortalRequest(c, svc, http.MethodGet, "/internal/portal/me")
	})
	portal.POST("/tokens", func(c *gin.Context) {
		proxyMCPPortalRequest(c, svc, http.MethodPost, "/internal/portal/tokens")
	})
	portal.DELETE("/tokens/:id", func(c *gin.Context) {
		tokenID := strings.TrimSpace(c.Param("id"))
		if !mcpPortalTokenIDRe.MatchString(tokenID) {
			fail(c, http.StatusBadRequest, errors.New("密钥标识格式无效"))
			return
		}
		proxyMCPPortalRequest(c, svc, http.MethodDelete, "/internal/portal/tokens/"+tokenID)
	})
	portal.PATCH("/tokens/:id", func(c *gin.Context) {
		tokenID := strings.TrimSpace(c.Param("id"))
		if !mcpPortalTokenIDRe.MatchString(tokenID) {
			fail(c, http.StatusBadRequest, errors.New("密钥标识格式无效"))
			return
		}
		proxyMCPPortalRequest(c, svc, http.MethodPatch, "/internal/portal/tokens/"+tokenID)
	})
}

func mcpPortalInternalBaseURL() string {
	raw := strings.TrimRight(strings.TrimSpace(os.Getenv("CANVAS_MCP_INTERNAL_URL")), "/")
	if raw == "" {
		return "http://huabu-mcp:8095"
	}
	return raw
}

func proxyMCPPortalRequest(c *gin.Context, svc *service.Service, method, targetPath string) {
	secret, _, enabled := mcpBridgeConfig()
	if !enabled {
		fail(c, http.StatusNotFound, errors.New("三方智能体mcp 扩展未启用"))
		return
	}
	user, err := currentUser(c, svc)
	if err != nil {
		failService(c, err)
		return
	}
	var bodyReader io.Reader
	if method == http.MethodPost || method == http.MethodPatch {
		raw, readErr := io.ReadAll(io.LimitReader(c.Request.Body, 32<<10))
		if readErr != nil {
			fail(c, http.StatusBadRequest, errors.New("读取请求内容失败"))
			return
		}
		bodyReader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(c.Request.Context(), method, mcpPortalInternalBaseURL()+targetPath, bodyReader)
	if err != nil {
		fail(c, http.StatusInternalServerError, errors.New("构造内部 MCP 请求失败"))
		return
	}
	req.Header.Set(mcpBridgeSecretHeader, secret)
	req.Header.Set(mcpBridgeUserIDHeader, user.ID)
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := mcpPortalClient.Do(req)
	if err != nil {
		fail(c, http.StatusBadGateway, errors.New("独立 MCP 服务暂不可用，请稍后重试"))
		return
	}
	defer resp.Body.Close()
	respBytes, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		fail(c, http.StatusBadGateway, errors.New("读取 MCP 服务响应失败"))
		return
	}
	var decoded any
	if err := json.Unmarshal(respBytes, &decoded); err != nil {
		fail(c, http.StatusBadGateway, errors.New("MCP 服务返回了无效数据"))
		return
	}
	if resp.StatusCode >= 400 {
		msg := "MCP 服务处理失败"
		if obj, isMap := decoded.(map[string]any); isMap {
			if rawErr, hasErr := obj["error"].(string); hasErr && strings.TrimSpace(rawErr) != "" {
				msg = strings.TrimSpace(rawErr)
			}
		}
		fail(c, resp.StatusCode, errors.New(msg))
		return
	}
	ok(c, decoded)
}

func mcpBridgeConfig() (secret string, publicBase string, enabled bool) {
	secret = strings.TrimSpace(os.Getenv("CANVAS_MCP_BRIDGE_SECRET"))
	publicBase = strings.TrimRight(strings.TrimSpace(os.Getenv("CANVAS_MCP_PUBLIC_BASE_URL")), "/")
	return secret, publicBase, len(secret) >= 24
}

func requireMCPBridgeAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		secret, _, enabled := mcpBridgeConfig()
		if !enabled {
			fail(c, http.StatusNotFound, errors.New("外部 MCP 扩展未启用"))
			c.Abort()
			return
		}
		if strings.TrimSpace(c.GetHeader("X-Forwarded-For")) != "" && os.Getenv("CANVAS_MCP_BRIDGE_ALLOW_FORWARDED") != "true" {
			fail(c, http.StatusForbidden, errors.New("禁止经公网代理访问内部 MCP 桥接接口"))
			c.Abort()
			return
		}
		provided := strings.TrimSpace(c.GetHeader(mcpBridgeSecretHeader))
		if len(provided) != len(secret) || subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
			fail(c, http.StatusUnauthorized, errors.New("内部 MCP 桥接密钥无效"))
			c.Abort()
			return
		}
		if strings.TrimSpace(c.GetHeader(mcpBridgeUserIDHeader)) == "" {
			fail(c, http.StatusBadRequest, errors.New("缺少目标用户标识"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func validatedMCPCallbackURL(rawRedirect, publicBase string) (*url.URL, error) {
	base, err := url.Parse(publicBase)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, errors.New("MCP 公开回调地址配置无效")
	}
	if strings.TrimSpace(rawRedirect) == "" {
		return url.Parse(publicBase + "/auth/callback")
	}
	expectedPath := strings.TrimRight(base.Path, "/") + "/auth/callback"
	target, err := url.Parse(strings.TrimSpace(rawRedirect))
	if err != nil || target.Scheme != base.Scheme || !strings.EqualFold(target.Host, base.Host) || target.Path != expectedPath {
		return nil, errors.New("不允许跳转到未授权的 MCP 回调地址")
	}
	return target, nil
}
