package database

import (
	"fmt"
	"os"
	"testing"
	"time"

	"gorm.io/gorm"
	"huabutv/backend/internal/model"
)

func TestLegacyCostMigrationPreservesHistory(t *testing.T) {
	t.Run("sqlite", func(t *testing.T) {
		db, err := Open(Config{Driver: "sqlite", DSN: "file:legacy-cost-migration?mode=memory&cache=shared"})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, _ := db.DB()
		defer sqlDB.Close()
		checkLegacyCostMigration(t, db)
	})
	t.Run("postgres", func(t *testing.T) {
		dsn := os.Getenv("CANVAS_TEST_POSTGRES_DSN")
		if dsn == "" {
			t.Skip("CANVAS_TEST_POSTGRES_DSN is not configured")
		}
		base, err := Open(Config{Driver: "postgres", DSN: dsn})
		if err != nil {
			t.Fatal(err)
		}
		baseSQL, _ := base.DB()
		defer baseSQL.Close()
		schema := fmt.Sprintf("legacy_cost_%d", time.Now().UnixNano())
		if err = base.Exec(`CREATE SCHEMA "` + schema + `"`).Error; err != nil {
			t.Fatal(err)
		}
		defer func() { _ = base.Exec(`DROP SCHEMA "` + schema + `" CASCADE`).Error }()
		testDSN, err := postgresDSNWithSearchPath(dsn, schema)
		if err != nil {
			t.Fatal(err)
		}
		db, err := Open(Config{Driver: "postgres", DSN: testDSN})
		if err != nil {
			t.Fatal(err)
		}
		sqlDB, _ := db.DB()
		defer sqlDB.Close()
		checkLegacyCostMigration(t, db)
	})
}

func checkLegacyCostMigration(t *testing.T, db *gorm.DB) {
	t.Helper()
	var err error
	for _, table := range []string{"channel_model_price_tiers", "billing_orders"} {
		if err = db.Exec("CREATE TABLE " + table + " (id text PRIMARY KEY, cost_input_token_price_microcredits bigint NOT NULL DEFAULT 0)").Error; err != nil {
			t.Fatal(err)
		}
		if err = db.Exec("INSERT INTO " + table + " (id,cost_input_token_price_microcredits) VALUES ('history',12345)").Error; err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err = migrateLegacyCostRules(db); err != nil {
			t.Fatal(err)
		}
	}
	for _, table := range []string{"channel_model_price_tiers", "billing_orders"} {
		var row struct {
			CostInputTokenPriceMicrocredits int64
			CostTokenPriceRules             string
			CostSyncFingerprint             string
		}
		if err = db.Table(table).Where("id = ?", "history").Scan(&row).Error; err != nil {
			t.Fatal(err)
		}
		if row.CostInputTokenPriceMicrocredits != 12345 || row.CostTokenPriceRules != "[]" || row.CostSyncFingerprint != "" {
			t.Fatalf("history changed %+v", row)
		}
	}
	if !db.Migrator().HasColumn(&model.BillingOrder{}, "cost_token_price_rules") {
		t.Fatal("snapshot column missing")
	}
}
