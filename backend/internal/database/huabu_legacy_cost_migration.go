package database

import (
	"gorm.io/gorm"
)

// Production already recorded the text-cost migration as version 92. Keep that
// receipt immutable and shift official migrations from 92 onward by one.
const huabuSchemaOffset int64 = 1

func huabuSchemaMigrations(official []migration) []migration {
	result := make([]migration, 0, len(official)+1)
	inserted := false
	for _, item := range official {
		if item.version >= 92 {
			if !inserted {
				result = append(result, migration{version: 92, name: "model_sync_text_cost_rules", checksum: "sha256:model-sync-text-cost-rules-v92", apply: migrateLegacyCostRules})
				inserted = true
			}
			item.version += huabuSchemaOffset
		}
		result = append(result, item)
	}
	return result
}

func migrateLegacyCostRules(tx *gorm.DB) error {
	// Keep the original column definitions independent of the live pricing model.
	for _, table := range []string{"channel_model_price_tiers", "billing_orders"} {
		if !tx.Migrator().HasTable(table) {
			continue
		}
		for _, column := range []struct{ name, definition string }{
			{"cost_token_price_rules", "text NOT NULL DEFAULT '[]'"},
			{"cost_sync_fingerprint", "varchar(64) NOT NULL DEFAULT ''"},
		} {
			if tx.Migrator().HasColumn(table, column.name) {
				continue
			}
			if err := tx.Exec("ALTER TABLE " + table + " ADD COLUMN " + column.name + " " + column.definition).Error; err != nil {
				return err
			}
		}
	}
	return nil
}
