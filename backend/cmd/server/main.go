package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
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
	"github.com/redis/go-redis/v9"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--healthcheck" {
		client := &http.Client{Timeout: 3 * time.Second}
		resp, err := client.Get("http://127.0.0.1:18080/healthz")
		if err != nil || resp.StatusCode != http.StatusOK {
			os.Exit(1)
		}
		os.Exit(0)
	}
	if strings.EqualFold(os.Getenv("APP_ENV"), "production") {
		gin.SetMode(gin.ReleaseMode)
	}
	addr := envOr("APP_ADDR", ":18080")
	dataDir := envOr("APP_DATA_DIR", "./.local/data")
	publicBase := strings.TrimSpace(os.Getenv("APP_PUBLIC_BASE_URL"))

	crypto, err := kernel.LoadOrCreateCrypto(dataDir, os.Getenv("APP_MASTER_KEY_HEX"))
	if err != nil {
		slog.Error("init crypto failed", "err", err)
		os.Exit(1)
	}

	db, err := database.Open(database.Options{
		Driver:      os.Getenv("DB_DRIVER"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		DataDir:     dataDir,
	})
	if err != nil {
		slog.Error("init database failed", "err", err)
		os.Exit(1)
	}
	defer db.Close()

	var redisClient *redis.Client
	if redisURL := strings.TrimSpace(os.Getenv("REDIS_URL")); redisURL != "" {
		if opt, parseErr := redis.ParseURL(redisURL); parseErr == nil {
			rc := redis.NewClient(opt)
			pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			if pingErr := rc.Ping(pingCtx).Err(); pingErr == nil {
				redisClient = rc
				defer rc.Close()
				slog.Info("redis connected")
			} else {
				slog.Warn("redis unavailable, falling back to in-memory limiter", "err", pingErr)
				_ = rc.Close()
			}
			cancel()
		}
	}

	ob := outbound.NewManager(splitCSV(os.Getenv("APP_ALLOWED_PRIVATE_HOSTS")))
	cfgCenter := configcenter.New(db, crypto, publicBase)
	ob.SetUserAgentResolver(cfgCenter.OutboundUserAgent)

	worker := kernel.NewSafeWorker()
	limiter := auth.NewRateLimiter(redisClient)
	authSvc := auth.NewService(db, cfgCenter, limiter)
	billSvc := billing.NewService(db, cfgCenter)
	authSvc.SetSignupHook(func(ctx context.Context, userID string, bonus int64) {
		_, _ = billSvc.Grant(ctx, userID, bonus, "signup_bonus", userID, "新用户注册体验积分")
	})

	storeSvc := storage.NewService(db, cfgCenter, ob, dataDir)
	protoEng := protocol.NewEngine(db, ob)
	canvasSvc := canvas.NewService(db)
	extSvc := extension.NewService(db, crypto)
	extSvc.SetChangeHook(cfgCenter.Invalidate)
	taskSvc := task.NewService(db, crypto, cfgCenter, billSvc, storeSvc, protoEng, worker)

	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 15*time.Second)
	if err := protoEng.EnsureBuiltins(bootCtx); err != nil {
		slog.Error("seed builtin protocols failed", "err", err)
		os.Exit(1)
	}
	if err := extSvc.EnsureBuiltinDemo(bootCtx); err != nil {
		slog.Error("seed builtin demo extension failed", "err", err)
		os.Exit(1)
	}
	if err := authSvc.EnsureBootstrapAdmin(bootCtx, os.Getenv("BOOTSTRAP_ADMIN_USERNAME"), os.Getenv("BOOTSTRAP_ADMIN_PASSWORD")); err != nil {
		slog.Error("bootstrap admin failed", "err", err)
		os.Exit(1)
	}
	cancelBoot()

	worker.GoLoop("session-cleanup", func(ctx context.Context) {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				authSvc.CleanupExpiredSessions(ctx)
			}
		}
	})

	r := gin.New()
	r.Use(gin.Recovery())
	trusted := splitCSV(envOr("APP_TRUSTED_PROXIES", "127.0.0.1,::1"))
	if err := r.SetTrustedProxies(trusted); err != nil {
		slog.Error("invalid APP_TRUSTED_PROXIES", "err", err)
		os.Exit(1)
	}
	r.Use(corsMiddleware(splitCSV(os.Getenv("APP_CORS_ORIGINS")), publicBase))

	httpapi.Register(r, &httpapi.Services{
		Config:         cfgCenter,
		Auth:           authSvc,
		Billing:        billSvc,
		Storage:        storeSvc,
		Protocol:       protoEng,
		Task:           taskSvc,
		Canvas:         canvasSvc,
		Extension:      extSvc,
		InternalSecret: strings.TrimSpace(os.Getenv("KERNEL_INTERNAL_SECRET")),
		SecureCookie:   strings.HasPrefix(strings.ToLower(publicBase), "https://"),
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           r,
		ReadHeaderTimeout: 15 * time.Second,
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		slog.Info("huabutv-canvas server listening", "addr", addr, "db", db.Driver)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("http server error", "err", err)
			os.Exit(1)
		}
	}()

	<-stop
	slog.Info("shutting down gracefully...")
	shutCtx, cancelShut := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelShut()
	_ = srv.Shutdown(shutCtx)
	_ = worker.Shutdown(shutCtx)
	slog.Info("shutdown complete")
}

func corsMiddleware(allowed []string, publicBase string) gin.HandlerFunc {
	allowSet := make(map[string]struct{}, len(allowed)+1)
	for _, o := range allowed {
		if o == "*" {
			continue // Never reflect '*' with Allow-Credentials: true.
		}
		allowSet[strings.TrimRight(o, "/")] = struct{}{}
	}
	if publicBase != "" {
		allowSet[strings.TrimRight(publicBase, "/")] = struct{}{}
	}
	return func(c *gin.Context) {
		origin := strings.TrimRight(strings.TrimSpace(c.GetHeader("Origin")), "/")
		if origin != "" {
			if _, ok := allowSet[origin]; ok {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Content-Type, X-Idempotency-Key")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitCSV(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
