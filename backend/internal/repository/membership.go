package repository

import (
	"errors"
	"fmt"
	"sort"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"huabutv/backend/internal/model"
)

var ErrMembershipGroupMissing = errors.New("membership group missing")

func (r *Repository) SaveMembershipCard(product *model.TopupProduct) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		var group model.UserGroup
		err := tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("code = ?", product.MembershipGroup).Take(&group).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return ErrMembershipGroupMissing
		}
		if err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"amount_fen", "currency", "credits_microcredits", "enabled", "membership_group", "updated_by", "updated_at"}),
		}).Create(product).Error
	})
}

func (r *Repository) MembershipPeriods(userID string, now time.Time) ([]model.MembershipPeriod, error) {
	rows := []model.MembershipPeriod{}
	nowUTC := now.UTC()
	err := r.db.Model(&model.PaymentOrder{}).Select("product_name, membership_group, membership_starts_at, membership_ends_at").
		Where("user_id = ? AND product_kind = ? AND status = ? AND membership_ends_at > ?", userID, model.TopupProductKindMembership, model.PaymentOrderCredited, nowUTC).
		Order("membership_starts_at").Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	var redeemRows []struct {
		MembershipGroup    string    `gorm:"column:membership_group"`
		MembershipDays     int       `gorm:"column:membership_days"`
		MembershipStartsAt time.Time `gorm:"column:membership_starts_at"`
		MembershipEndsAt   time.Time `gorm:"column:membership_ends_at"`
		BatchNote          string    `gorm:"column:batch_note"`
	}
	err = r.db.Model(&model.RedeemCode{}).
		Select("redeem_codes.membership_group, redeem_codes.membership_days, redeem_codes.membership_starts_at, redeem_codes.membership_ends_at, COALESCE(redeem_batches.note, '') AS batch_note").
		Joins("LEFT JOIN redeem_batches ON redeem_batches.id = redeem_codes.batch_id").
		Where("redeem_codes.redeemed_by = ? AND redeem_codes.kind = ? AND redeem_codes.status = ? AND redeem_codes.membership_starts_at IS NOT NULL AND redeem_codes.membership_ends_at > ?",
			userID, model.RedeemKindMembership, model.RedeemCodeRedeemed, nowUTC).
		Order("redeem_codes.membership_starts_at").Scan(&redeemRows).Error
	if err != nil {
		return nil, err
	}
	for _, item := range redeemRows {
		name := item.BatchNote
		if name == "" {
			name = fmt.Sprintf("兑换码会员卡（%d 天）", item.MembershipDays)
		}
		rows = append(rows, model.MembershipPeriod{
			ProductName:        name,
			MembershipGroup:    item.MembershipGroup,
			MembershipStartsAt: item.MembershipStartsAt,
			MembershipEndsAt:   item.MembershipEndsAt,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		return rows[i].MembershipStartsAt.Before(rows[j].MembershipStartsAt)
	})
	return rows, nil
}

func (r *Repository) ActiveMembershipPeriod(userID string, now time.Time) (*model.PaymentOrder, error) {
	nowUTC := now.UTC()
	var result model.PaymentOrder
	err := r.db.Select("membership_group, membership_ends_at").Where("user_id = ? AND product_kind = ? AND status = ? AND membership_starts_at <= ? AND membership_ends_at > ?",
		userID, model.TopupProductKindMembership, model.PaymentOrderCredited, nowUTC, nowUTC).Take(&result).Error
	if err == nil {
		return &result, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return &result, err
	}
	var redeemCode model.RedeemCode
	err = r.db.Select("membership_group, membership_ends_at").Where("redeemed_by = ? AND kind = ? AND status = ? AND membership_starts_at <= ? AND membership_ends_at > ?",
		userID, model.RedeemKindMembership, model.RedeemCodeRedeemed, nowUTC, nowUTC).Take(&redeemCode).Error
	if err != nil {
		return &result, err
	}
	result.MembershipGroup = redeemCode.MembershipGroup
	result.MembershipEndsAt = redeemCode.MembershipEndsAt
	return &result, nil
}

// 以账号行串行化来自不同订单的发放。每张卡独占一段 [start,end)，按实际到账顺序衔接。
func grantMembership(tx *gorm.DB, order *model.PaymentOrder, now time.Time) error {
	if order.MembershipGroup == "" || order.MembershipDays <= 0 || order.MembershipDays > 365 || order.CreditsMicrocredits < 0 {
		return ErrPaymentOrderStateConflict
	}
	var user model.User
	if err := tx.Select("id", "membership_until").Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", order.UserID).Error; err != nil {
		return err
	}
	start := now.UTC()
	if user.MembershipUntil != nil && user.MembershipUntil.After(start) {
		start = user.MembershipUntil.UTC()
	}
	end := start.AddDate(0, 0, order.MembershipDays)
	if err := tx.Model(order).Updates(map[string]any{"membership_starts_at": start, "membership_ends_at": end}).Error; err != nil {
		return err
	}
	return tx.Table("users").Where("id = ?", order.UserID).Update("membership_until", end).Error
}

func membershipReferencesGroup(tx *gorm.DB, code string) (bool, error) {
	var count int64
	if err := tx.Model(&model.TopupProduct{}).Where("membership_group = ?", code).Count(&count).Error; err != nil || count > 0 {
		return count > 0, err
	}
	// 渠道可能迟到补单，未发放订单仍需兑现下单时的分组。
	nowUTC := time.Now().UTC()
	if err := tx.Model(&model.PaymentOrder{}).Where("membership_group = ? AND (status <> ? OR membership_ends_at > ?)", code, model.PaymentOrderCredited, nowUTC).Count(&count).Error; err != nil || count > 0 {
		return count > 0, err
	}
	// 未使用或仍在有效期内的会员兑换码同样绑定该分组。
	err := tx.Model(&model.RedeemCode{}).Where("kind = ? AND membership_group = ? AND ((status = ? AND (expires_at IS NULL OR expires_at > ?)) OR (status = ? AND membership_ends_at > ?))",
		model.RedeemKindMembership, code, model.RedeemCodeUnused, nowUTC, model.RedeemCodeRedeemed, nowUTC).Count(&count).Error
	return count > 0, err
}
