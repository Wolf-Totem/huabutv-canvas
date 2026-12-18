package database

import (
	"huabutv/backend/internal/model"

	"gorm.io/gorm"
)

// migrateRedeemCodeMultiRewards 为兑换码批次与单码补齐多类型权益字段（积分 / 存储容量 / 会员卡）。
// 既有旧数据保持 kind='credits' 与零值容量/会员列，完全向后兼容。
func migrateRedeemCodeMultiRewards(tx *gorm.DB) error {
	for _, entry := range []struct {
		table  any
		fields []string
	}{
		{&model.RedeemBatch{}, []string{"Kind", "StorageBytes", "StorageDurationDays", "MembershipGroup", "MembershipDays"}},
		{&model.RedeemCode{}, []string{"Kind", "StorageBytes", "StorageDurationDays", "MembershipGroup", "MembershipDays", "MembershipStartsAt", "MembershipEndsAt"}},
	} {
		for _, field := range entry.fields {
			if !tx.Migrator().HasColumn(entry.table, field) {
				if err := tx.Migrator().AddColumn(entry.table, field); err != nil {
					return err
				}
			}
		}
	}
	if err := tx.Model(&model.RedeemBatch{}).Where("kind IS NULL OR kind = ''").Update("kind", model.RedeemKindCredits).Error; err != nil {
		return err
	}
	if err := tx.Model(&model.RedeemCode{}).Where("kind IS NULL OR kind = ''").Update("kind", model.RedeemKindCredits).Error; err != nil {
		return err
	}
	if !tx.Migrator().HasIndex(&model.RedeemCode{}, "MembershipEndsAt") {
		if err := tx.Migrator().CreateIndex(&model.RedeemCode{}, "MembershipEndsAt"); err != nil {
			return err
		}
	}
	return nil
}
