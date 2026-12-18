package database

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"huabutv/backend/internal/model"
)

func TestHuabuSchemaPreservesOfficialMigrationContracts(t *testing.T) {
	if CurrentSchemaVersion != 127 || huabuSchemaOffset != 1 {
		t.Fatalf("local schema = %d, offset = %d, want 127 and 1", CurrentSchemaVersion, huabuSchemaOffset)
	}
	expected := map[int64]string{
		92: "model_sync_text_cost_rules", 93: "drama_reference_controls",
		94: "ecommerce_round_history", 95: "drama_cast_styles_import",
		96: "ark_private_asset_binding_identity", 97: "canvas_unified_text_nodes",
		98: "channel_websites", 99: "api_log_generation_content",
		100: "site_traffic_events", 101: "agent_mcp_connections",
		102: "creation_conversation_history", 103: "wechat_oauth", 104: "mcp_tenant_boundaries",
		105: "agent_storage_limits", 106: "image_usage_billing", 107: "team_workspaces",
		108: "company_workgroups", 109: "shared_workspace_content", 110: "model_protocol_releases",
		111: "cloud_agent_history_archives",
		112: "redeem_batch_limits_and_capability_pools", 113: "drama_cast_category",
		114: "drama_episode_rewrite_review", 115: "api_log_protocol_snapshot",
		116: "drama_episode_novel_dialogue_mode", 117: "drama_episode_source_windows",
		118: "drama_settings_presets", 119: "drama_video_edit_points",
		120: "creative_mcp_market_templates", 121: "drama_batch_pipeline",
		122: "discover_canvases", 123: "resource_objects",
		124: "canvas_transfer", 125: "task_resource_references",
		126: "payment_reconciliation_bill_import", 127: "database_backup_jobs",
	}
	expectedChecksums := map[int64]string{
		92:  "sha256:model-sync-text-cost-rules-v92",
		97:  "sha256:canvas-unified-text-nodes-v96",
		110: "sha256:model-protocol-releases-v109",
		111: "sha256:cloud-agent-history-archives-v110-20261123",
		112: "sha256:redeem-batch-limits-and-capability-pools-v111-20261125",
		113: "sha256:drama-cast-category-v112",
		114: "sha256:drama-episode-rewrite-review-v113",
		115: "sha256:api-log-protocol-snapshot-v114",
		116: "sha256:drama-episode-novel-dialogue-mode-v115",
		117: "sha256:drama-episode-source-windows-v116",
		118: "sha256:drama-settings-presets-v117",
		119: "sha256:drama-video-edit-points-v118",
		120: "sha256:creative-mcp-market-templates-v119",
	}
	seen := map[int64]bool{}
	for _, item := range schemaMigrations {
		if seen[item.version] {
			t.Fatalf("duplicate migration %d", item.version)
		}
		seen[item.version] = true
		if name, ok := expected[item.version]; ok {
			if item.name != name {
				t.Fatalf("migration %d = %s, want %s", item.version, item.name, name)
			}
			delete(expected, item.version)
		}
		if checksum, ok := expectedChecksums[item.version]; ok && item.checksum != checksum {
			t.Fatalf("migration %d checksum = %s, want %s", item.version, item.checksum, checksum)
		}
	}
	if len(expected) != 0 {
		t.Fatalf("missing migrations: %v", expected)
	}
}

func TestHuabuSchemaUpgradePreservesApplied110(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "upgrade-110.db")})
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
	// Reconstruct the v1.8.7.1 ledger and remove the new archive table so the
	// upgrade must execute 111, rather than merely validate an existing receipt.
	if err := db.Where("version > ?", 110).Delete(&schemaMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropTable(&model.CloudAgentHistoryArchive{}); err != nil {
		t.Fatal(err)
	}
	var before []schemaMigration
	if err := db.Order("version").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 || before[len(before)-1].Version != 110 {
		t.Fatal("missing v1.8.7.1 migration ledger")
	}
	for _, receipt := range before {
		appliedAt := time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC).Add(time.Duration(receipt.Version) * time.Second)
		if err := db.Model(&schemaMigration{}).Where("version = ?", receipt.Version).Update("applied_at", appliedAt).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := db.Order("version").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	last := before[len(before)-1]
	if last.Name != "model_protocol_releases" || last.Checksum != "sha256:model-protocol-releases-v109" {
		t.Fatalf("legacy 110 receipt changed: %+v", last)
	}
	var firstUpgrade []schemaMigration
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatal(err)
		}
		if err := RequireSchemaVersion(db); err != nil {
			t.Fatal(err)
		}
		var after []schemaMigration
		if err := db.Where("version <= ?", 110).Order("version").Find(&after).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("upgrade %d rewrote old receipt identity, checksum or applied_at", attempt+1)
		}
		var added schemaMigration
		if err := db.First(&added, "version = ?", 111).Error; err != nil {
			t.Fatal(err)
		}
		if added.Name != "cloud_agent_history_archives" || added.Checksum != "sha256:cloud-agent-history-archives-v110-20261123" || added.AppliedAt.IsZero() {
			t.Fatalf("invalid new 111 receipt: %+v", added)
		}
		if !db.Migrator().HasTable(&model.CloudAgentHistoryArchive{}) {
			t.Fatal("migration 111 did not create history archives")
		}
		var all []schemaMigration
		if err := db.Order("version").Find(&all).Error; err != nil {
			t.Fatal(err)
		}
		if want := len(before) + int(CurrentSchemaVersion-110); len(all) != want {
			t.Fatalf("receipt count = %d, want %d", len(all), want)
		}
		if attempt == 0 {
			firstUpgrade = all
		} else if !reflect.DeepEqual(firstUpgrade, all) {
			t.Fatal("second migration rewrote receipts, including new 111 applied_at")
		}
	}
}

func TestHuabuSchemaUpgradePreservesApplied111(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "upgrade-111.db")})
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
	account := model.CreditAccount{ID: "legacy-account", UserID: "legacy-user", Kind: "personal", AvailableMicrocredits: 987654, ReservedMicrocredits: 12345, Version: 37}
	if err := db.Create(&account).Error; err != nil {
		t.Fatal(err)
	}
	order := model.BillingOrder{ID: "legacy-order", UserID: account.UserID, BillingAccountID: account.ID, IdempotencyKey: "legacy-key", Capability: "image", BillingMode: "fixed_request", Status: model.BillingStatusReserved, AmountMicrocredits: 12345, ReservedAmountMicrocredits: 12345}
	if err := db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	const legacyRules = `[{"enabled":true,"inputTokenPriceMicrocredits":123}]`
	if err := db.Exec("UPDATE billing_orders SET cost_token_price_rules = ?, cost_sync_fingerprint = ? WHERE id = ?", legacyRules, "legacy-fingerprint", order.ID).Error; err != nil {
		t.Fatal(err)
	}
	var beforeAccount model.CreditAccount
	var beforeOrder model.BillingOrder
	if err := db.First(&beforeAccount, "id = ?", account.ID).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.First(&beforeOrder, "id = ?", order.ID).Error; err != nil {
		t.Fatal(err)
	}
	// Reconstruct the deployed 111 schema so all nine new steps must actually
	// add their columns/tables/index, not just record receipts on a fresh schema.
	columns := []struct {
		table string
		names []string
	}{
		{"redeem_batches", []string{"one_per_user", "allowed_capability"}},
		{"credit_accounts", []string{"image_available_microcredits", "image_reserved_microcredits", "video_available_microcredits", "video_reserved_microcredits"}},
		{"billing_orders", []string{"image_reserved_microcredits", "video_reserved_microcredits", "image_actual_microcredits", "video_actual_microcredits"}},
		{"drama_casts", []string{"category"}},
		{"drama_episodes", []string{"rewrite_review_required", "novel_dialogue_mode", "source_windows_json"}},
		{"drama_jobs", []string{"run_while_paused"}},
		{"api_call_logs", []string{"protocol_plugin_id", "protocol_plugin_name", "protocol_plugin_version", "protocol_provider_id"}},
		{"drama_segments", []string{"prompt_content_duration_ms", "video_content_duration_ms"}},
		{"drama_takes", []string{"content_duration_ms"}},
	}
	for _, target := range columns {
		for _, column := range target.names {
			if err := db.Exec("ALTER TABLE " + target.table + " DROP COLUMN " + column).Error; err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := db.Migrator().DropTable(&model.DramaSettingsPreset{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrator().DropIndex(&model.RedeemCode{}, "idx_redeem_codes_batch_status_user"); err != nil {
		t.Fatal(err)
	}
	newTemplates := []string{"builtin-exa", "builtin-va-collections", "builtin-brollvia", "builtin-mapbox"}
	if err := db.Where("id IN ?", newTemplates).Delete(&model.MCPServerTemplate{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("version > ?", 111).Delete(&schemaMigration{}).Error; err != nil {
		t.Fatal(err)
	}
	stamp := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	if err := db.Model(&schemaMigration{}).Where("version <= ?", 111).Update("applied_at", stamp).Error; err != nil {
		t.Fatal(err)
	}
	var before []schemaMigration
	if err := db.Order("version").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	if len(before) == 0 {
		t.Fatal("missing deployed migration ledger")
	}
	last := before[len(before)-1]
	if last.Version != 111 || last.Name != "cloud_agent_history_archives" || last.Checksum != "sha256:cloud-agent-history-archives-v110-20261123" {
		t.Fatalf("legacy 111 receipt changed: %+v", last)
	}
	if status, err := ReadSchemaStatus(db); err != nil || status.Current != 111 || status.Ready {
		t.Fatalf("expected pending upgrade from 111: %+v, %v", status, err)
	}
	var firstUpgrade []schemaMigration
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatal(err)
		}
		if err := RequireSchemaVersion(db); err != nil {
			t.Fatal(err)
		}
		var after []schemaMigration
		if err := db.Where("version <= ?", 111).Order("version").Find(&after).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatalf("upgrade %d rewrote deployed receipts", attempt+1)
		}
		var afterAccount model.CreditAccount
		var afterOrder model.BillingOrder
		if err := db.First(&afterAccount, "id = ?", account.ID).Error; err != nil {
			t.Fatal(err)
		}
		if err := db.First(&afterOrder, "id = ?", order.ID).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(beforeAccount, afterAccount) || !reflect.DeepEqual(beforeOrder, afterOrder) {
			t.Fatal("upgrade changed balances, account version or the legacy billing snapshot")
		}
		var preserved int64
		if err := db.Table("billing_orders").Where("id = ? AND cost_token_price_rules = ? AND cost_sync_fingerprint = ?", order.ID, legacyRules, "legacy-fingerprint").Count(&preserved).Error; err != nil || preserved != 1 {
			t.Fatalf("legacy cost snapshot lost: %d %v", preserved, err)
		}
		for _, target := range columns {
			for _, column := range target.names {
				if !db.Migrator().HasColumn(target.table, column) {
					t.Fatalf("missing %s.%s", target.table, column)
				}
			}
		}
		if !db.Migrator().HasTable(&model.DramaSettingsPreset{}) || !db.Migrator().HasIndex(&model.RedeemCode{}, "idx_redeem_codes_batch_status_user") {
			t.Fatal("missing new preset table or redeem batch index")
		}
		var templateCount int64
		if err := db.Model(&model.MCPServerTemplate{}).Where("id IN ?", newTemplates).Count(&templateCount).Error; err != nil || templateCount != int64(len(newTemplates)) {
			t.Fatalf("creative templates = %d: %v", templateCount, err)
		}
		var all []schemaMigration
		if err := db.Order("version").Find(&all).Error; err != nil {
			t.Fatal(err)
		}
		if len(all) != len(before)+16 || all[len(all)-1].Version != 127 {
			t.Fatalf("expected sixteen new receipts through 127, got %+v", all)
		}
		if attempt == 0 {
			firstUpgrade = all
		} else if !reflect.DeepEqual(firstUpgrade, all) {
			t.Fatal("second migration rewrote receipts, including new applied_at values")
		}
	}
}

func TestHuabuSchemaUpgradePreservesApplied92(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "upgrade.db")})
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
	// Reconstruct the deployed custom schema without changing any old receipt.
	for _, statement := range []string{
		"DELETE FROM schema_migrations WHERE version >= 93",
		"ALTER TABLE drama_casts DROP COLUMN image_prompt",
		"ALTER TABLE drama_segments DROP COLUMN reference_images_json",
		"ALTER TABLE drama_segments DROP COLUMN audio_cast_ids_json",
		"INSERT INTO drama_casts (id, appearance) VALUES ('preserved-cast', 'white coat')",
		"INSERT INTO channel_model_price_tiers (id, cost_token_price_rules, cost_sync_fingerprint) VALUES ('preserved-cost', 'old-price-rules', 'old-fingerprint')",
	} {
		if err := db.Exec(statement).Error; err != nil {
			t.Fatal(err)
		}
	}
	var before []schemaMigration
	if err := db.Order("version").Find(&before).Error; err != nil {
		t.Fatal(err)
	}
	last := before[len(before)-1]
	if last.Version != 92 || last.Name != "model_sync_text_cost_rules" || last.Checksum != "sha256:model-sync-text-cost-rules-v92" {
		t.Fatalf("legacy receipt changed: %+v", last)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := MigrateSchema(db); err != nil {
			t.Fatal(err)
		}
		var after []schemaMigration
		if err := db.Where("version <= ?", 92).Order("version").Find(&after).Error; err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(before, after) {
			t.Fatal("upgrade rewrote an applied migration receipt")
		}
		var official schemaMigration
		if err := db.First(&official, "version = ?", 93).Error; err != nil || official.Name != "drama_reference_controls" {
			t.Fatalf("official migration missing: %+v %v", official, err)
		}
		for table, columns := range map[string][]string{"drama_casts": {"image_prompt"}, "drama_segments": {"reference_images_json", "audio_cast_ids_json"}} {
			for _, column := range columns {
				if !db.Migrator().HasColumn(table, column) {
					t.Fatalf("missing %s.%s", table, column)
				}
			}
		}
		var appearance, rules, fingerprint string
		db.Raw("SELECT appearance FROM drama_casts WHERE id = 'preserved-cast'").Scan(&appearance)
		db.Raw("SELECT cost_token_price_rules FROM channel_model_price_tiers WHERE id = 'preserved-cost'").Scan(&rules)
		db.Raw("SELECT cost_sync_fingerprint FROM channel_model_price_tiers WHERE id = 'preserved-cost'").Scan(&fingerprint)
		if appearance != "white coat" || rules != "old-price-rules" || fingerprint != "old-fingerprint" {
			t.Fatal("upgrade changed existing business data")
		}
	}
}
