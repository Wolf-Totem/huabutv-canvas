package main

import (
	"context"
	"errors"
	"huabutv/backend/internal/mediaextension"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func main() {
	limit, err := strconv.ParseInt(os.Getenv("MEDIA_CACHE_MAX_BYTES"), 10, 64)
	if err != nil {
		log.Fatal("MEDIA_CACHE_MAX_BYTES required")
	}
	c, err := mediaextension.New(os.Getenv("MEDIA_CACHE_DIR"), os.Getenv("MEDIA_CACHE_TOKEN"), limit, strings.Split(os.Getenv("MEDIA_ORIGIN_HOSTS"), ","))
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if c.Cleanup() != nil {
					log.Print("cache cleanup failed")
				}
			}
		}
	}()

	s := &http.Server{
		Addr:              ":8090",
		Handler:           c,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       20 * time.Second,
		WriteTimeout:      30 * time.Minute,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = s.Shutdown(shutdownCtx)
	}()
	if err := s.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}
