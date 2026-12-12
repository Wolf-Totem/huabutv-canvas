package main

import (
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"yingce/backend/internal/mediaextension"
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
	go func() {
		for range time.NewTicker(time.Minute).C {
			if c.Cleanup() != nil {
				log.Print("cache cleanup failed")
			}
		}
	}()
	s := &http.Server{Addr: ":8090", Handler: c, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 30 * time.Minute, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Fatal(s.ListenAndServe())
}
