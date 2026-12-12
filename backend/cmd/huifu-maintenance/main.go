package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"huabutv/backend/internal/app"
	"huabutv/backend/internal/database"
	"huabutv/backend/internal/repository"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Huifu maintenance failed; inspect the private maintenance log")
		os.Exit(1)
	}
}

func run() error {
	allowlist := flag.String("orders", "", "JSON array of explicitly approved order IDs")
	closeOrder := flag.Bool("close", false, "apply verified results using the original host transactions")
	flag.Parse()
	if os.Getenv("CANVAS_HUIFU_MAINTENANCE_CONFIRM") != "verified-backup-no-workers" || *allowlist == "" {
		return fmt.Errorf("explicit confirmation and order allowlist required")
	}
	raw, err := os.ReadFile(*allowlist)
	if err != nil {
		return err
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil || len(ids) == 0 || len(ids) > 11 {
		return fmt.Errorf("allowlist must contain 1 to 11 orders")
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if len(id) < 32 || len(id) > 36 || seen[id] {
			return fmt.Errorf("invalid or duplicate order ID")
		}
		seen[id] = true
	}
	db, err := database.Open(database.Config{Driver: "postgres", DSN: os.Getenv("DATABASE_URL")})
	if err != nil {
		return err
	}
	pool, err := db.DB()
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := database.RequireSchemaVersion(db); err != nil {
		return err
	}
	svc := app.New(repository.New(db), os.Getenv("CANVAS_BACKEND_DATA_DIR"))
	// No StartWorker, migration, new orders, or runtime lifecycle operations.
	encoder := json.NewEncoder(os.Stdout)
	for _, id := range ids {
		ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
		result, err := svc.ReconcileLegacyHuifuOrder(ctx, id, *closeOrder)
		cancel()
		item := map[string]any{"id": id, "closeRequested": *closeOrder, "result": result}
		if err != nil {
			item["error"] = err.Error()
		}
		if err := encoder.Encode(item); err != nil {
			return err
		}
	}
	return nil
}
