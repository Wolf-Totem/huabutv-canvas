package httpapi

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/auth"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/billing"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/canvas"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/extension"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/protocol"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/storage"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/task"
	"github.com/gin-gonic/gin"
)

type Services struct {
	Config         *configcenter.Center
	Auth           *auth.Service
	Billing        *billing.Service
	Storage        *storage.Service
	Protocol       *protocol.Engine
	Task           *task.Service
	Canvas         *canvas.Service
	Extension      *extension.Service
	InternalSecret string
	SecureCookie   bool
}

const ctxUserKey = "huabutv.user"

func Register(r *gin.Engine, s *Services) {
	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "time": time.Now().UTC().Format(time.RFC3339)})
	})

	api := r.Group("/api/v1")
	api.Use(defaultBodyLimit(4 << 20))

	// === 1. Global Config Bootstrap (ONE single unified endpoint for guests & users, ETag 304) ===
	api.GET("/config/bootstrap", func(c *gin.Context) {
		user := s.optionalUser(c)
		isAdmin := user != nil && user.Role == auth.RoleAdmin
		extData, err := s.Extension.BootstrapData(c.Request.Context(), isAdmin)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		var sessionObj any
		if user != nil {
			acc, _ := s.Billing.Account(c.Request.Context(), user.ID)
			sessionObj = gin.H{"user": user, "account": acc}
		}
		payload, etag, err := s.Config.BuildBootstrap(c.Request.Context(), sessionObj, extData)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.Header("ETag", etag)
		if strings.TrimSpace(c.GetHeader("If-None-Match")) == etag {
			c.Status(http.StatusNotModified)
			return
		}
		kernel.OK(c, payload)
	})

	// === 2. Auth ===
	api.POST("/auth/register", func(c *gin.Context) {
		var req struct {
			Username    string `json:"username"`
			Email       string `json:"email"`
			DisplayName string `json:"displayName"`
			Password    string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "请填写完整的注册信息"))
			return
		}
		user, token, err := s.Auth.Register(c.Request.Context(), req.Username, req.Email, req.DisplayName, req.Password, c.ClientIP())
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		s.setSessionCookie(c, token)
		kernel.OK(c, gin.H{"user": user})
	})

	api.POST("/auth/login", func(c *gin.Context) {
		var req struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "请输入用户名和密码"))
			return
		}
		user, token, err := s.Auth.Login(c.Request.Context(), req.Username, req.Password, c.ClientIP(), c.GetHeader("User-Agent"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		s.setSessionCookie(c, token)
		kernel.OK(c, gin.H{"user": user})
	})

	api.POST("/auth/logout", func(c *gin.Context) {
		if token, err := c.Cookie(auth.SessionCookie); err == nil {
			_ = s.Auth.Logout(c.Request.Context(), token)
		}
		s.clearSessionCookie(c)
		kernel.OK(c, gin.H{"ok": true})
	})

	// === 3. Authenticated User APIs ===
	authed := api.Group("")
	authed.Use(s.requireAuth())

	authed.PATCH("/account/profile", func(c *gin.Context) {
		u := mustUser(c)
		var req struct {
			DisplayName string `json:"displayName"`
			Email       string `json:"email"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "资料格式错误"))
			return
		}
		updated, err := s.Auth.UpdateProfile(c.Request.Context(), u.ID, req.DisplayName, req.Email)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, updated)
	})

	// Wallet & Billing
	authed.GET("/wallet", func(c *gin.Context) {
		u := mustUser(c)
		limit, offset := parsePage(c, 20)
		acc, err := s.Billing.Account(c.Request.Context(), u.ID)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		ledger, total, err := s.Billing.ListLedger(c.Request.Context(), u.ID, limit, offset)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"account": acc, "ledger": ledger, "total": total})
	})

	authed.POST("/wallet/checkin", func(c *gin.Context) {
		u := mustUser(c)
		acc, bonus, err := s.Billing.DailyCheckin(c.Request.Context(), u.ID)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"account": acc, "bonusMicrocredits": bonus})
	})

	// Models & Tasks
	authed.GET("/models", func(c *gin.Context) {
		list, err := s.Task.ListModels(c.Request.Context(), true)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"models": list})
	})

	authed.GET("/tasks", func(c *gin.Context) {
		u := mustUser(c)
		limit, offset := parsePage(c, 20)
		list, total, err := s.Task.List(c.Request.Context(), u.ID, limit, offset)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"tasks": list, "total": total})
	})

	authed.POST("/tasks", func(c *gin.Context) {
		u := mustUser(c)
		var req task.CreateTaskInput
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "任务参数格式错误"))
			return
		}
		if req.IdempotencyKey == "" {
			req.IdempotencyKey = c.GetHeader("X-Idempotency-Key")
		}
		t, reused, err := s.Task.CreateTask(c.Request.Context(), u.ID, req)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"task": t, "reused": reused})
	})

	authed.GET("/tasks/:id", func(c *gin.Context) {
		u := mustUser(c)
		t, err := s.Task.Get(c.Request.Context(), u.ID, c.Param("id"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, t)
	})

	authed.GET("/tasks/:id/events", func(c *gin.Context) {
		u := mustUser(c)
		t, err := s.Task.Get(c.Request.Context(), u.ID, c.Param("id"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		c.Header("Content-Type", "text/event-stream; charset=utf-8")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		c.Header("X-Accel-Buffering", "no")

		send := func(ev task.Event) bool {
			raw, _ := json.Marshal(ev)
			if _, werr := fmt.Fprintf(c.Writer, "data: %s\n\n", raw); werr != nil {
				return false
			}
			c.Writer.Flush()
			return true
		}
		if !send(task.Event{TaskID: t.ID, Status: t.Status, Progress: t.Progress, Message: t.ErrorMsg}) {
			return
		}
		if t.Status == task.StatusSucceeded || t.Status == task.StatusFailed || t.Status == task.StatusCancelled {
			return
		}
		ch, unsub := s.Task.Subscribe(t.ID)
		defer unsub()
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.Request.Context().Done():
				return
			case <-ticker.C:
				if _, werr := fmt.Fprint(c.Writer, ": ping\n\n"); werr != nil {
					return
				}
				c.Writer.Flush()
			case ev, ok := <-ch:
				if !ok || !send(ev) {
					return
				}
				if ev.Status == task.StatusSucceeded || ev.Status == task.StatusFailed || ev.Status == task.StatusCancelled {
					return
				}
			}
		}
	})

	// Assets (override body limit using global LimitsConfig)
	authed.GET("/assets", func(c *gin.Context) {
		u := mustUser(c)
		limit, offset := parsePage(c, 40)
		list, total, err := s.Storage.List(c.Request.Context(), u.ID, c.Query("kind"), c.Query("folder"), limit, offset)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		used, _ := s.Storage.UserUsedBytes(c.Request.Context(), u.ID)
		kernel.OK(c, gin.H{"assets": list, "total": total, "usedBytes": used})
	})

	authed.POST("/assets/upload", func(c *gin.Context) {
		u := mustUser(c)
		snap, _ := s.Config.Snapshot(c.Request.Context())
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, (int64(snap.Limits.ResourceUploadMB)+2)<<20)
		fh, err := c.FormFile("file")
		if err != nil {
			kernel.Fail(c, kernel.BadRequest("missing_file", "请选择要上传的文件"))
			return
		}
		f, err := fh.Open()
		if err != nil {
			kernel.Fail(c, kernel.BadRequest("open_file_failed", "读取上传文件失败"))
			return
		}
		defer f.Close()
		asset, err := s.Storage.SaveStream(c.Request.Context(), u.ID, c.PostForm("folder"), fh.Filename, fh.Header.Get("Content-Type"), f)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, asset)
	})

	authed.POST("/assets/import-url", func(c *gin.Context) {
		u := mustUser(c)
		var req struct {
			URL    string `json:"url"`
			Folder string `json:"folder"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.URL) == "" {
			kernel.Fail(c, kernel.BadRequest("invalid_url", "请提供有效的远程媒体链接"))
			return
		}
		asset, err := s.Storage.ImportRemoteURL(c.Request.Context(), u.ID, req.Folder, req.URL)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, asset)
	})

	authed.GET("/assets/:id/file", func(c *gin.Context) {
		u := mustUser(c)
		a, err := s.Storage.Get(c.Request.Context(), u.ID, c.Param("id"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		if a.StorageDriver == "s3" && a.PublicURL != "" && !strings.HasPrefix(a.PublicURL, "/api/") {
			c.Redirect(http.StatusFound, a.PublicURL)
			return
		}
		c.Header("X-Content-Type-Options", "nosniff")
		c.File(s.Storage.LocalFilePath(a))
	})

	authed.DELETE("/assets/:id", func(c *gin.Context) {
		u := mustUser(c)
		if err := s.Storage.Delete(c.Request.Context(), u.ID, c.Param("id")); err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"deleted": true})
	})

	// Canvases (single-canvas incremental persistence with optimistic revision lock)
	authed.GET("/canvases", func(c *gin.Context) {
		u := mustUser(c)
		limit, offset := parsePage(c, 20)
		list, total, err := s.Canvas.List(c.Request.Context(), u.ID, limit, offset)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"canvases": list, "total": total})
	})

	authed.POST("/canvases", func(c *gin.Context) {
		u := mustUser(c)
		var req struct {
			Title       string          `json:"title"`
			Description string          `json:"description"`
			Snapshot    json.RawMessage `json:"snapshot"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "画布参数无效"))
			return
		}
		p, err := s.Canvas.Create(c.Request.Context(), u.ID, req.Title, req.Description, req.Snapshot)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, p)
	})

	authed.GET("/canvases/:id", func(c *gin.Context) {
		u := mustUser(c)
		p, err := s.Canvas.Get(c.Request.Context(), u.ID, c.Param("id"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, p)
	})

	authed.PUT("/canvases/:id", func(c *gin.Context) {
		u := mustUser(c)
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<20)
		var req struct {
			Title            string          `json:"title"`
			Description      string          `json:"description"`
			ExpectedRevision int64           `json:"expectedRevision"`
			Snapshot         json.RawMessage `json:"snapshot"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "画布保存数据无效"))
			return
		}
		p, err := s.Canvas.Save(c.Request.Context(), u.ID, c.Param("id"), req.Title, req.Description, req.ExpectedRevision, req.Snapshot)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, p)
	})

	authed.DELETE("/canvases/:id", func(c *gin.Context) {
		u := mustUser(c)
		if err := s.Canvas.Delete(c.Request.Context(), u.ID, c.Param("id")); err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"deleted": true})
	})

	// === 4. Extension Gateway (User Scope: SDUI page fetch + Sidecar proxy) ===
	authed.GET("/ext/:extId/sdui/:pageKey", func(c *gin.Context) {
		page, err := s.Extension.GetSDUIPage(c.Request.Context(), c.Param("extId"), c.Param("pageKey"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, page)
	})

	authed.Any("/ext/:extId/proxy/*subpath", func(c *gin.Context) {
		u := mustUser(c)
		status, hdrs, body, err := s.Extension.ProxyRequest(
			c.Request.Context(), c.Param("extId"), c.Param("subpath"),
			c.Request.Method, c.Request.URL.RawQuery, c.GetHeader("Content-Type"),
			c.Request.Body, u.ID, u.Role,
		)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		if ct := hdrs.Get("Content-Type"); ct != "" {
			c.Header("Content-Type", ct)
		}
		c.Data(status, c.Writer.Header().Get("Content-Type"), body)
	})

	// === 5. Admin APIs (Single Unified Config API + Channels/Models/Protocols/Users/Extensions) ===
	admin := authed.Group("/admin")
	admin.Use(s.requireAdmin())

	admin.GET("/config", func(c *gin.Context) {
		var domains []string
		if raw := strings.TrimSpace(c.Query("domains")); raw != "" {
			for _, d := range strings.Split(raw, ",") {
				if trimmed := strings.TrimSpace(d); trimmed != "" {
					domains = append(domains, trimmed)
				}
			}
		}
		data, rev, err := s.Config.AdminDomains(c.Request.Context(), domains)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"revision": rev, "domains": data})
	})

	admin.GET("/config/:domain", func(c *gin.Context) {
		val, rev, err := s.Config.AdminDomain(c.Request.Context(), c.Param("domain"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"revision": rev, "domain": c.Param("domain"), "value": val})
	})

	updateConfig := func(c *gin.Context) {
		u := mustUser(c)
		raw, err := io.ReadAll(c.Request.Body)
		if err != nil {
			kernel.Fail(c, kernel.BadRequest("read_failed", "读取配置内容失败"))
			return
		}
		domain := c.Param("domain")
		val, rev, err := s.Config.UpdateDomain(c.Request.Context(), domain, raw, u.ID)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		s.Auth.AppendAudit(c.Request.Context(), u.ID, "config.update", "config", domain, "更新全局配置域 "+domain, c.ClientIP())
		kernel.OK(c, gin.H{"revision": rev, "domain": domain, "value": val})
	}
	admin.PUT("/config/:domain", updateConfig)
	admin.PATCH("/config/:domain", updateConfig)

	// Admin Users & Credits
	admin.GET("/users", func(c *gin.Context) {
		limit, offset := parsePage(c, 20)
		list, total, err := s.Auth.ListUsers(c.Request.Context(), c.Query("q"), limit, offset)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"users": list, "total": total})
	})

	admin.PATCH("/users/:id", func(c *gin.Context) {
		u := mustUser(c)
		var req struct {
			Role   string `json:"role"`
			Status string `json:"status"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "参数格式错误"))
			return
		}
		updated, err := s.Auth.UpdateUserRoleStatus(c.Request.Context(), u.ID, c.Param("id"), req.Role, req.Status)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		s.Auth.AppendAudit(c.Request.Context(), u.ID, "user.update", "user", updated.ID, fmt.Sprintf("role=%s status=%s", updated.Role, updated.Status), c.ClientIP())
		kernel.OK(c, updated)
	})

	admin.POST("/users/:id/credits", func(c *gin.Context) {
		u := mustUser(c)
		var req struct {
			DeltaMicrocredits int64  `json:"deltaMicrocredits"`
			Summary           string `json:"summary"`
		}
		if err := c.ShouldBindJSON(&req); err != nil || req.DeltaMicrocredits == 0 {
			kernel.Fail(c, kernel.BadRequest("invalid_amount", "请填写非零积分变更数值"))
			return
		}
		if req.Summary == "" {
			req.Summary = "管理员调账"
		}
		acc, err := s.Billing.Grant(c.Request.Context(), c.Param("id"), req.DeltaMicrocredits, "admin_adjustment", u.ID, req.Summary)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		s.Auth.AppendAudit(c.Request.Context(), u.ID, "credits.adjust", "user", c.Param("id"), req.Summary, c.ClientIP())
		kernel.OK(c, acc)
	})

	// Admin Channels, Models & Declarative Protocol Packages
	admin.GET("/channels", func(c *gin.Context) {
		list, err := s.Task.ListChannels(c.Request.Context())
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"channels": list})
	})

	admin.POST("/channels", func(c *gin.Context) {
		var req task.Channel
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "渠道参数无效"))
			return
		}
		ch, err := s.Task.UpsertChannel(c.Request.Context(), req)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, ch)
	})

	admin.DELETE("/channels/:id", func(c *gin.Context) {
		if err := s.Task.DeleteChannel(c.Request.Context(), c.Param("id")); err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"deleted": true})
	})

	admin.GET("/models", func(c *gin.Context) {
		list, err := s.Task.ListModels(c.Request.Context(), false)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"models": list})
	})

	admin.POST("/models", func(c *gin.Context) {
		var req task.ChannelModel
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "模型参数无效"))
			return
		}
		m, err := s.Task.UpsertModel(c.Request.Context(), req)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, m)
	})

	admin.DELETE("/models/:id", func(c *gin.Context) {
		if err := s.Task.DeleteModel(c.Request.Context(), c.Param("id")); err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"deleted": true})
	})

	admin.GET("/protocols", func(c *gin.Context) {
		list, err := s.Protocol.List(c.Request.Context())
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"protocols": list})
	})

	admin.POST("/protocols", func(c *gin.Context) {
		var req struct {
			Manifest protocol.Manifest `json:"manifest"`
			Enabled  bool              `json:"enabled"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "协议包 JSON 格式无效"))
			return
		}
		rec, err := s.Protocol.UpsertPackage(c.Request.Context(), req.Manifest, req.Enabled)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, rec)
	})

	// Admin Extensions Registry
	admin.GET("/extensions", func(c *gin.Context) {
		list, err := s.Extension.List(c.Request.Context())
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"extensions": list})
	})

	admin.POST("/extensions", func(c *gin.Context) {
		var req extension.UpsertInput
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "扩展配置 JSON 无效"))
			return
		}
		rec, err := s.Extension.Upsert(c.Request.Context(), req)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, rec)
	})

	admin.DELETE("/extensions/:id", func(c *gin.Context) {
		if err := s.Extension.Delete(c.Request.Context(), c.Param("id")); err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"deleted": true})
	})

	admin.Any("/ext/:extId/proxy/*subpath", func(c *gin.Context) {
		u := mustUser(c)
		status, hdrs, body, err := s.Extension.ProxyRequest(
			c.Request.Context(), c.Param("extId"), c.Param("subpath"),
			c.Request.Method, c.Request.URL.RawQuery, c.GetHeader("Content-Type"),
			c.Request.Body, u.ID, u.Role,
		)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		if ct := hdrs.Get("Content-Type"); ct != "" {
			c.Header("Content-Type", ct)
		}
		c.Data(status, c.Writer.Header().Get("Content-Type"), body)
	})

	// === 6. Internal Kernel Bus (/api/v1/internal/kernel/v1/*) for Sidecar Extensions ===
	internal := api.Group("/internal/kernel/v1")
	internal.Use(s.requireInternalSecret())

	internal.GET("/users/:userId/account", func(c *gin.Context) {
		u, err := s.Auth.GetUserByID(c.Request.Context(), c.Param("userId"))
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		if u.Status != auth.StatusActive {
			kernel.Fail(c, kernel.Forbidden("account_disabled", "该用户已停用"))
			return
		}
		acc, err := s.Billing.Account(c.Request.Context(), u.ID)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"user": u, "account": acc})
	})

	internal.POST("/users/:userId/credits/reserve", func(c *gin.Context) {
		u, err := s.Auth.GetUserByID(c.Request.Context(), c.Param("userId"))
		if err != nil || u.Status != auth.StatusActive {
			kernel.Fail(c, kernel.Forbidden("account_disabled", "用户不存在或已停用"))
			return
		}
		var req struct {
			IdempotencyKey     string `json:"idempotencyKey"`
			AmountMicrocredits int64  `json:"amountMicrocredits"`
			Summary            string `json:"summary"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "参数无效"))
			return
		}
		ord, reused, err := s.Billing.Reserve(c.Request.Context(), u.ID, req.IdempotencyKey, "", req.AmountMicrocredits, req.Summary)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"order": ord, "reused": reused})
	})

	internal.POST("/users/:userId/credits/settle", func(c *gin.Context) {
		var req struct {
			OrderID            string `json:"orderId"`
			ActualMicrocredits int64  `json:"actualMicrocredits"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "参数无效"))
			return
		}
		ord, err := s.Billing.Settle(c.Request.Context(), c.Param("userId"), req.OrderID, req.ActualMicrocredits)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, ord)
	})

	internal.POST("/users/:userId/credits/refund", func(c *gin.Context) {
		var req struct {
			OrderID string `json:"orderId"`
			Reason  string `json:"reason"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "参数无效"))
			return
		}
		ord, err := s.Billing.Refund(c.Request.Context(), c.Param("userId"), req.OrderID, req.Reason)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, ord)
	})

	internal.POST("/users/:userId/tasks", func(c *gin.Context) {
		u, err := s.Auth.GetUserByID(c.Request.Context(), c.Param("userId"))
		if err != nil || u.Status != auth.StatusActive {
			kernel.Fail(c, kernel.Forbidden("account_disabled", "用户不存在或已停用"))
			return
		}
		var req task.CreateTaskInput
		if err := c.ShouldBindJSON(&req); err != nil {
			kernel.Fail(c, kernel.BadRequest("invalid_json", "任务参数无效"))
			return
		}
		t, reused, err := s.Task.CreateTask(c.Request.Context(), u.ID, req)
		if err != nil {
			kernel.Fail(c, err)
			return
		}
		kernel.OK(c, gin.H{"task": t, "reused": reused})
	})
}

func defaultBodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body != nil {
			c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		}
		c.Next()
	}
}

func (s *Services) optionalUser(c *gin.Context) *auth.User {
	token, err := c.Cookie(auth.SessionCookie)
	if err != nil || strings.TrimSpace(token) == "" {
		return nil
	}
	u, err := s.Auth.AuthenticateToken(c.Request.Context(), token)
	if err != nil {
		return nil
	}
	return u
}

func (s *Services) requireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		token, err := c.Cookie(auth.SessionCookie)
		if err != nil || strings.TrimSpace(token) == "" {
			kernel.Fail(c, kernel.Unauthorized("请先登录"))
			c.Abort()
			return
		}
		u, err := s.Auth.AuthenticateToken(c.Request.Context(), token)
		if err != nil {
			kernel.Fail(c, err)
			c.Abort()
			return
		}
		c.Set(ctxUserKey, u)
		c.Next()
	}
}

func (s *Services) requireAdmin() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := mustUser(c)
		if u.Role != auth.RoleAdmin {
			kernel.Fail(c, kernel.Forbidden("admin_required", "需要管理员权限"))
			c.Abort()
			return
		}
		c.Next()
	}
}

func (s *Services) requireInternalSecret() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Fail closed as 404 when secret is unconfigured or request came through an external proxy.
		if len(s.InternalSecret) < 16 || c.GetHeader("X-Forwarded-For") != "" {
			c.Status(http.StatusNotFound)
			c.Abort()
			return
		}
		provided := strings.TrimSpace(c.GetHeader("X-Kernel-Internal-Secret"))
		if subtle.ConstantTimeCompare([]byte(provided), []byte(s.InternalSecret)) != 1 {
			c.Status(http.StatusUnauthorized)
			c.Abort()
			return
		}
		c.Next()
	}
}

func mustUser(c *gin.Context) *auth.User {
	v, _ := c.Get(ctxUserKey)
	return v.(*auth.User)
}

func (s *Services) setSessionCookie(c *gin.Context, token string) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.SessionCookie, token, 7*86400, "/", "", s.SecureCookie, true)
}

func (s *Services) clearSessionCookie(c *gin.Context) {
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(auth.SessionCookie, "", -1, "/", "", s.SecureCookie, true)
}

func parsePage(c *gin.Context, defaultLimit int) (int, int) {
	limit := defaultLimit
	if v, err := strconv.Atoi(c.Query("pageSize")); err == nil && v > 0 && v <= 100 {
		limit = v
	}
	page := 1
	if v, err := strconv.Atoi(c.Query("page")); err == nil && v > 0 {
		page = v
	}
	return limit, (page - 1) * limit
}
