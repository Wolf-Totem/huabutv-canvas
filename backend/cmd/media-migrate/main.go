package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"huabutv/backend/internal/app"
	"huabutv/backend/internal/database"
	"os"
)

func main() {
	target := flag.String("target", "", "private target configuration JSON")
	manifest := flag.String("manifest", "", "private manifest inside data directory")
	flag.Parse()
	if *target == "" || *manifest == "" {
		fmt.Fprintln(os.Stderr, "target and manifest required")
		os.Exit(1)
	}
	db, err := database.Open(database.Config{Driver: "postgres", DSN: os.Getenv("DATABASE_URL")})
	if err != nil {
		fmt.Fprintln(os.Stderr, "database unavailable")
		os.Exit(1)
	}
	if err = database.RequireSchemaVersion(db); err != nil {
		fmt.Fprintln(os.Stderr, "schema is not ready")
		os.Exit(1)
	}
	report, err := app.RunR2Migration(db, os.Getenv("CANVAS_BACKEND_DATA_DIR"), *target, *manifest)
	if err != nil {
		fmt.Fprintln(os.Stderr, "media migration stopped:", err)
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(map[string]any{"completed": report.Completed, "migratedItems": len(report.Items), "referenceChanges": report.ReferenceChanges, "bucket": report.Bucket})
}
