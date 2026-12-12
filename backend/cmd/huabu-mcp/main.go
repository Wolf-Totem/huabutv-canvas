package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"huabutv/backend/internal/mcpserver"
)

func main() {
	cfg, err := mcpserver.LoadConfigFromEnv()
	if err != nil {
		log.Fatalf("huabu-mcp 配置无效: %v", err)
	}
	store, err := mcpserver.OpenStore(cfg.DBPath())
	if err != nil {
		log.Fatalf("huabu-mcp 初始化存储失败: %v", err)
	}
	defer store.Close()

	bridge := mcpserver.NewBridgeClient(cfg.BackendInternalURL, cfg.BridgeSecret)
	handler := mcpserver.NewServer(cfg, store, bridge)

	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		log.Printf("huabu-mcp 已启动: listen=%s public=%s backend=%s", cfg.ListenAddr, cfg.PublicBaseURL, cfg.BackendInternalURL)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("huabu-mcp 服务异常退出: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
