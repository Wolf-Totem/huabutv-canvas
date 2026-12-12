package main

import (
	"fmt"

	"gorm.io/gorm"
)

// The normal migration copies only active models. Refuse to discard archived data.
func verifyRetiredExtensionHistory(source *gorm.DB) error {
	for _, table := range []string{
		"image_generation_batches", "storyboard_direct_documents", "agent_sites", "agent_domains",
		"agent_wallets", "agent_ledger_entries", "agent_withdrawals", "agent_billing_snapshots",
		"agent_work_items", "agent_application_policies", "agent_applications", "agent_fee_refund_accounts",
		"agent_fee_refund_sources", "agent_fee_refund_allocations", "agent_announcement_scopes", "agent_announcement_policies",
	} {
		if !source.Migrator().HasTable(table) {
			continue
		}
		var count int64
		if err := source.Table(table).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("source contains retired history in %s; use a verified historical-data migration", table)
		}
	}
	for _, field := range []struct{ table, name, predicate string }{
		{"tasks", "image_batch_id", "image_batch_id <> ''"},
		{"tasks", "image_batch_index", "image_batch_index <> 0"},
		{"tasks", "image_batch_pending", "image_batch_pending = TRUE"},
		{"users", "agent_site_id", "agent_site_id <> ''"},
		{"redeem_codes", "agent_site_id", "agent_site_id <> ''"},
		{"billing_orders", "agent_site_id", "agent_site_id <> ''"},
		{"payment_orders", "agent_site_id", "agent_site_id <> ''"},
		{"payment_orders", "agent_purpose", "agent_purpose <> ''"},
		{"billing_orders", "cost_token_price_rules", "cost_token_price_rules NOT IN ('', '[]', 'null')"},
		{"billing_orders", "cost_sync_fingerprint", "cost_sync_fingerprint <> ''"},
		{"channel_model_price_tiers", "cost_token_price_rules", "cost_token_price_rules NOT IN ('', '[]', 'null')"},
		{"channel_model_price_tiers", "cost_sync_fingerprint", "cost_sync_fingerprint <> ''"},
	} {
		if !source.Migrator().HasColumn(field.table, field.name) {
			continue
		}
		var count int64
		if err := source.Table(field.table).Where(field.predicate).Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return fmt.Errorf("source contains retired metadata in %s.%s; use a verified historical-data migration before switching databases", field.table, field.name)
		}
	}
	return nil
}
