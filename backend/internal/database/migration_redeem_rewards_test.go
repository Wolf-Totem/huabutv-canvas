package database

import (
	"path/filepath"
	"testing"

	"huabutv/backend/internal/model"
)

func TestMigrateRedeemCodeMultiRewardsIdempotent(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "redeem-rewards.db")})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if err := MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.RedeemBatch{
		ID: "legacy-batch", Kind: "", AmountMicrocredits: 1_000_000, Count: 1, Note: "legacy",
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.RedeemCode{
		ID: "legacy-code", BatchID: "legacy-batch", Kind: "", CodeHash: "legacy-hash", CodeSuffix: "abcd", AmountMicrocredits: 1_000_000, Status: model.RedeemCodeUnused,
	}).Error; err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := migrateRedeemCodeMultiRewards(db); err != nil {
			t.Fatalf("run %d failed: %v", i+1, err)
		}
	}
	var batch model.RedeemBatch
	if err := db.First(&batch, "id = ?", "legacy-batch").Error; err != nil {
		t.Fatal(err)
	}
	if batch.Kind != model.RedeemKindCredits {
		t.Fatalf("batch.Kind = %q, want %q", batch.Kind, model.RedeemKindCredits)
	}
	var code model.RedeemCode
	if err := db.First(&code, "id = ?", "legacy-code").Error; err != nil {
		t.Fatal(err)
	}
	if code.Kind != model.RedeemKindCredits {
		t.Fatalf("code.Kind = %q, want %q", code.Kind, model.RedeemKindCredits)
	}
}
