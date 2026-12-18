package database

import (
	"huabutv/backend/internal/model"

	"gorm.io/gorm"
)

// migratePaymentReconciliationBillImport 放宽支付对账明细的外部订单号/交易号/币种列宽并补齐分段入库字段，
// 防止支付宝等渠道超长单号导致对账回滚，并支持自动续跑。
func migratePaymentReconciliationBillImport(tx *gorm.DB) error {
	for _, change := range []struct {
		entity any
		fields []string
	}{
		{&model.PaymentReconciliationRun{}, []string{"BillImportedAt", "AttemptID"}},
		{&model.PaymentReconciliationItem{}, []string{"ProviderPaidAt", "CheckedAt"}},
	} {
		if !tx.Migrator().HasTable(change.entity) {
			if err := tx.AutoMigrate(change.entity); err != nil {
				return err
			}
			continue
		}
		for _, field := range change.fields {
			if !tx.Migrator().HasColumn(change.entity, field) {
				if err := tx.Migrator().AddColumn(change.entity, field); err != nil {
					return err
				}
			}
		}
	}
	// These external identifiers are never used as database lookup keys.
	if err := tx.Exec("DROP INDEX IF EXISTS idx_payment_reconciliation_items_merchant_order_no").Error; err != nil {
		return err
	}
	if err := tx.Exec("DROP INDEX IF EXISTS idx_payment_reconciliation_items_provider_trade_no").Error; err != nil {
		return err
	}
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	return tx.Exec(`ALTER TABLE payment_reconciliation_items
		ALTER COLUMN merchant_order_no TYPE text,
		ALTER COLUMN provider_trade_no TYPE text,
		ALTER COLUMN currency TYPE text`).Error
}
