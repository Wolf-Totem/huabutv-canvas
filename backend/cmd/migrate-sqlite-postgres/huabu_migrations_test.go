package main

import (
	"strings"
	"testing"

	"huabutv/backend/internal/database"
)

func TestRetiredExtensionHistoryBlocksIncompleteMigration(t *testing.T) {
	for _, tc := range []struct {
		name    string
		setup   []string
		blocked bool
	}{
		{"fresh", nil, false},
		{"authored document", []string{"CREATE TABLE storyboard_direct_documents (id TEXT)", "INSERT INTO storyboard_direct_documents VALUES ('historic')"}, true},
		{"former tenant attribution", []string{"CREATE TABLE users (agent_site_id TEXT)", "INSERT INTO users VALUES ('historic')"}, true},
		{"historical pricing snapshot", []string{"CREATE TABLE billing_orders (cost_token_price_rules TEXT)", "INSERT INTO billing_orders VALUES ('[{}]')"}, true},
		{"empty_history", []string{"CREATE TABLE image_generation_batches (id TEXT)"}, false},
		{"receipt", []string{"CREATE TABLE image_generation_batches (id TEXT)", "INSERT INTO image_generation_batches VALUES ('historic')"}, true},
		{"task_link", []string{"CREATE TABLE tasks (image_batch_id TEXT)", "INSERT INTO tasks VALUES ('historic')"}, true},
		{"task_index", []string{"CREATE TABLE tasks (image_batch_index INTEGER)", "INSERT INTO tasks VALUES (1)"}, true},
		{"pending", []string{"CREATE TABLE tasks (image_batch_pending BOOLEAN)", "INSERT INTO tasks VALUES (TRUE)"}, true},
		{"ordinary", []string{"CREATE TABLE tasks (image_batch_id TEXT, image_batch_index INTEGER, image_batch_pending BOOLEAN)", "INSERT INTO tasks VALUES ('', 0, FALSE)"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := database.Open(database.Config{Driver: "sqlite", DSN: t.TempDir() + "/history.db"})
			if err != nil {
				t.Fatal(err)
			}
			connection, err := db.DB()
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = connection.Close() })
			for _, query := range tc.setup {
				if err := db.Exec(query).Error; err != nil {
					t.Fatal(err)
				}
			}
			// Query-only mode makes an accidental write in the guard fail the test.
			if err := db.Exec("PRAGMA query_only = ON").Error; err != nil {
				t.Fatal(err)
			}
			err = verifyRetiredExtensionHistory(db)
			if (err != nil) != tc.blocked {
				t.Fatalf("blocked = %v, want %v: %v", err != nil, tc.blocked, err)
			}
			if tc.blocked && !strings.Contains(err.Error(), "source contains retired") {
				t.Fatalf("unexpected failure instead of history protection: %v", err)
			}
		})
	}
}
