// 积分调整与兑换码批次。

package repository

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"huabutv/backend/internal/model"
)

type RedeemCodeResult struct {
	Account            *model.CreditAccount
	Code               model.RedeemCode
	BatchNote          string
	AllowedCapability  string
	StorageGrant       *model.UserStorageGrant
	MembershipStartsAt *time.Time
	MembershipEndsAt   *time.Time
}

func (r *Repository) AdjustCredits(userID string, actorUserID string, amount int64, note string) (*model.CreditAccount, error) {
	var account model.CreditAccount
	err := r.db.Transaction(func(tx *gorm.DB) error {
		account = model.CreditAccount{UserID: userID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error; err != nil {
			return err
		}
		accountQuery := tx.Model(&model.CreditAccount{}).Where("user_id = ?", userID)
		if amount < 0 {
			accountQuery = accountQuery.Where("available_microcredits + ? >= 0", amount)
		}
		updated := accountQuery.
			Updates(map[string]any{
				"available_microcredits": gorm.Expr("available_microcredits + ?", amount),
				"version":                gorm.Expr("version + 1"),
				"updated_at":             time.Now(),
			})
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return ErrInsufficientCredits
		}
		if err := tx.First(&account, "user_id = ?", userID).Error; err != nil {
			return err
		}
		entryType := model.CreditLedgerAdminAdjust
		if amount > 0 {
			entryType = model.CreditLedgerAdminGrant
		}
		return tx.Create(&model.CreditLedgerEntry{
			ID:                         newRepositoryID(),
			UserID:                     userID,
			Type:                       entryType,
			AmountMicrocredits:         amount,
			AvailableDeltaMicrocredits: amount,
			AvailableAfterMicrocredits: account.AvailableMicrocredits,
			ReservedAfterMicrocredits:  account.ReservedMicrocredits,
			ActorUserID:                actorUserID,
			Note:                       note,
		}).Error
	})
	return &account, err
}

func (r *Repository) CreateRedeemBatch(batch *model.RedeemBatch, codes []model.RedeemCode) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(batch).Error; err != nil {
			return err
		}
		return tx.CreateInBatches(&codes, 200).Error
	})
}

func (r *Repository) AdminRedeemBatches(keyword string, validity string, limit int, offset int) ([]model.RedeemBatch, int64, error) {
	var items []model.RedeemBatch
	var total int64
	query := r.db.Model(&model.RedeemBatch{})
	if value := strings.TrimSpace(keyword); value != "" {
		pattern := "%" + strings.ToLower(value) + "%"
		query = query.Where("lower(note) LIKE ? OR CAST(amount_microcredits AS TEXT) LIKE ? OR CAST(count AS TEXT) LIKE ?", pattern, pattern, pattern)
	}
	if validity == "active" {
		query = query.Where("expires_at IS NULL OR expires_at > ?", time.Now())
	} else if validity == "expired" {
		query = query.Where("expires_at IS NOT NULL AND expires_at <= ?", time.Now())
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	now := time.Now()
	listQuery := query.Select(`redeem_batches.id, redeem_batches.kind, redeem_batches.amount_microcredits,
		redeem_batches.storage_bytes, redeem_batches.storage_duration_days, redeem_batches.membership_group, redeem_batches.membership_days,
		redeem_batches.count, redeem_batches.note, redeem_batches.one_per_user, redeem_batches.allowed_capability, redeem_batches.created_by, redeem_batches.expires_at, redeem_batches.created_at,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'unused' AND (rc.expires_at IS NULL OR rc.expires_at > ?)) AS available_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'redeemed') AS redeemed_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'disabled') AS disabled_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'unused' AND rc.expires_at IS NOT NULL AND rc.expires_at <= ?) AS expired_count`, now, now)
	if err := listQuery.Order("created_at desc").Limit(limit).Offset(offset).Find(&items).Error; err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

func (r *Repository) RedeemBatch(id string) (*model.RedeemBatch, error) {
	var batch model.RedeemBatch
	now := time.Now()
	query := r.db.Model(&model.RedeemBatch{}).Select(`redeem_batches.*,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'unused' AND (rc.expires_at IS NULL OR rc.expires_at > ?)) AS available_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'redeemed') AS redeemed_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'disabled') AS disabled_count,
		(SELECT COUNT(*) FROM redeem_codes rc WHERE rc.batch_id = redeem_batches.id AND rc.status = 'unused' AND rc.expires_at IS NOT NULL AND rc.expires_at <= ?) AS expired_count`, now, now)
	if err := query.First(&batch, "redeem_batches.id = ?", id).Error; err != nil {
		return nil, err
	}
	return &batch, nil
}

func (r *Repository) AdminRedeemCodes(batchID string, status string, limit int, offset int) ([]AdminRedeemCodeRow, int64, error) {
	var items []AdminRedeemCodeRow
	var total int64
	query := r.db.Model(&model.RedeemCode{}).Where("redeem_codes.batch_id = ?", batchID)
	now := time.Now()
	switch status {
	case "available":
		query = query.Where("redeem_codes.status = ? AND (redeem_codes.expires_at IS NULL OR redeem_codes.expires_at > ?)", model.RedeemCodeUnused, now)
	case "redeemed":
		query = query.Where("redeem_codes.status = ?", model.RedeemCodeRedeemed)
	case "disabled":
		query = query.Where("redeem_codes.status = ?", model.RedeemCodeDisabled)
	case "expired":
		query = query.Where("redeem_codes.status = ? AND redeem_codes.expires_at IS NOT NULL AND redeem_codes.expires_at <= ?", model.RedeemCodeUnused, now)
	}
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := query.Select("redeem_codes.*, users.username AS redeemed_username, users.display_name AS redeemed_display_name").
		Joins("LEFT JOIN users ON users.id = redeem_codes.redeemed_by").
		Order("redeem_codes.created_at asc, redeem_codes.id asc").Limit(limit).Offset(offset).Scan(&items).Error
	return items, total, err
}

func (r *Repository) RedeemCode(userID string, codeHash string, redeemedIP string) (*model.CreditAccount, error) {
	result, err := r.RedeemCodeDetailed(userID, codeHash, redeemedIP)
	if err != nil {
		return nil, err
	}
	return result.Account, nil
}

func formatRedeemStorageLabel(bytes int64, durationDays int) string {
	const gb = int64(1024 * 1024 * 1024)
	const tb = gb * 1024
	var size string
	switch {
	case bytes >= tb && bytes%tb == 0:
		size = fmt.Sprintf("%d TB", bytes/tb)
	case bytes >= gb && bytes%gb == 0:
		size = fmt.Sprintf("%d GB", bytes/gb)
	case bytes >= gb:
		size = fmt.Sprintf("%.2f GB", float64(bytes)/float64(gb))
	default:
		size = fmt.Sprintf("%d MB", max(int64(1), bytes/(1024*1024)))
	}
	if durationDays <= 0 {
		return fmt.Sprintf("兑换码扩容 %s（永久）", size)
	}
	return fmt.Sprintf("兑换码扩容 %s（%d 天）", size, durationDays)
}

func (r *Repository) RedeemCodeDetailed(userID string, codeHash string, redeemedIP string) (*RedeemCodeResult, error) {
	result := &RedeemCodeResult{}
	var account model.CreditAccount
	err := r.db.Transaction(func(tx *gorm.DB) error {
		// 先创建并锁定当前用户积分账户行，使同一用户的并发兑换严格串行，防止绕过单批次限兑校验。
		account = model.CreditAccount{UserID: userID}
		if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&account).Error; err != nil {
			return err
		}
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&account, "user_id = ?", userID).Error; err != nil {
			return err
		}
		var code model.RedeemCode
		if err := tx.First(&code, "code_hash = ?", codeHash).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRedeemCodeInvalid
			}
			return err
		}
		now := time.Now()
		if code.Status != model.RedeemCodeUnused || (code.ExpiresAt != nil && !code.ExpiresAt.After(now)) {
			return ErrRedeemCodeInvalid
		}
		allowedCapability := model.RedeemCapabilityAll
		batchNote := ""
		if code.BatchID != "" {
			var batch model.RedeemBatch
			if err := tx.Select("id, kind, note, one_per_user, allowed_capability, storage_bytes, storage_duration_days, membership_group, membership_days").First(&batch, "id = ?", code.BatchID).Error; err != nil {
				if !errors.Is(err, gorm.ErrRecordNotFound) {
					return err
				}
			} else {
				allowedCapability = strings.ToLower(strings.TrimSpace(batch.AllowedCapability))
				batchNote = strings.TrimSpace(batch.Note)
				if strings.TrimSpace(code.Kind) == "" && strings.TrimSpace(batch.Kind) != "" {
					code.Kind = batch.Kind
				}
				if code.StorageBytes <= 0 && batch.StorageBytes > 0 {
					code.StorageBytes = batch.StorageBytes
					code.StorageDurationDays = batch.StorageDurationDays
				}
				if strings.TrimSpace(code.MembershipGroup) == "" && strings.TrimSpace(batch.MembershipGroup) != "" {
					code.MembershipGroup = batch.MembershipGroup
					code.MembershipDays = batch.MembershipDays
				}
				if batch.OnePerUser {
					var redeemedCount int64
					if err := tx.Model(&model.RedeemCode{}).
						Where("batch_id = ? AND status = ? AND redeemed_by = ?", code.BatchID, model.RedeemCodeRedeemed, userID).
						Count(&redeemedCount).Error; err != nil {
						return err
					}
					if redeemedCount > 0 {
						return ErrRedeemBatchAlreadyRedeemed
					}
				}
			}
		}
		kind := strings.ToLower(strings.TrimSpace(code.Kind))
		if kind == "" {
			kind = model.RedeemKindCredits
		}
		code.Kind = kind

		updates := map[string]any{
			"status":      model.RedeemCodeRedeemed,
			"redeemed_by": userID,
			"redeemed_at": &now,
			"redeemed_ip": redeemedIP,
			"updated_at":  now,
		}

		switch kind {
		case model.RedeemKindStorage:
			if code.StorageBytes <= 0 {
				return ErrRedeemCodeInvalid
			}
			query := tx.Model(&model.RedeemCode{}).Where("id = ? AND status = ?", code.ID, model.RedeemCodeUnused)
			if code.ExpiresAt != nil {
				query = query.Where("expires_at > ?", now)
			}
			updated := query.Updates(updates)
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				return ErrRedeemCodeInvalid
			}
			refKey := "redeem:" + code.ID
			productName := batchNote
			if productName == "" {
				productName = formatRedeemStorageLabel(code.StorageBytes, code.StorageDurationDays)
			}
			grant := model.UserStorageGrant{
				ID:           newRepositoryID(),
				UserID:       userID,
				Source:       model.UserStorageGrantSourceRedeem,
				ProductName:  productName,
				Bytes:        code.StorageBytes,
				DurationDays: code.StorageDurationDays,
				StartsAt:     now,
				ReferenceKey: &refKey,
				Note:         "兑换码存储空间扩容",
				CreatedAt:    now,
			}
			if code.StorageDurationDays > 0 {
				expires := now.Add(time.Duration(code.StorageDurationDays) * 24 * time.Hour)
				grant.ExpiresAt = &expires
			}
			created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "reference_key"}}, DoNothing: true}).Create(&grant)
			if created.Error != nil {
				return created.Error
			}
			if created.RowsAffected != 1 {
				return ErrRedeemCodeInvalid
			}
			result.StorageGrant = &grant

		case model.RedeemKindMembership:
			groupCode := strings.TrimSpace(code.MembershipGroup)
			if groupCode == "" || code.MembershipDays <= 0 || code.MembershipDays > 3650 {
				return ErrRedeemCodeInvalid
			}
			var group model.UserGroup
			if err := tx.Select("id").Clauses(clause.Locking{Strength: "SHARE"}).Where("code = ?", groupCode).Take(&group).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return ErrMembershipGroupMissing
				}
				return err
			}
			var user model.User
			if err := tx.Select("id", "membership_until").Clauses(clause.Locking{Strength: "UPDATE"}).First(&user, "id = ?", userID).Error; err != nil {
				return err
			}
			start := now.UTC()
			if user.MembershipUntil != nil && user.MembershipUntil.After(start) {
				start = user.MembershipUntil.UTC()
			}
			end := start.AddDate(0, 0, code.MembershipDays)
			updates["membership_starts_at"] = start
			updates["membership_ends_at"] = end
			query := tx.Model(&model.RedeemCode{}).Where("id = ? AND status = ?", code.ID, model.RedeemCodeUnused)
			if code.ExpiresAt != nil {
				query = query.Where("expires_at > ?", now)
			}
			updated := query.Updates(updates)
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				return ErrRedeemCodeInvalid
			}
			if err := tx.Table("users").Where("id = ?", userID).Update("membership_until", end).Error; err != nil {
				return err
			}
			code.MembershipStartsAt = &start
			code.MembershipEndsAt = &end
			result.MembershipStartsAt = &start
			result.MembershipEndsAt = &end
			if code.AmountMicrocredits > 0 {
				if err := tx.Model(&model.CreditAccount{}).Where("user_id = ?", userID).Updates(map[string]any{
					"available_microcredits": gorm.Expr("available_microcredits + ?", code.AmountMicrocredits),
					"version":                gorm.Expr("version + 1"),
					"updated_at":             now,
				}).Error; err != nil {
					return err
				}
				if err := tx.First(&account, "user_id = ?", userID).Error; err != nil {
					return err
				}
				note := "兑换码会员卡赠送"
				if batchNote != "" {
					note = batchNote + " · 兑换码会员卡赠送"
				}
				if err := tx.Create(&model.CreditLedgerEntry{
					ID:                         newRepositoryID(),
					UserID:                     userID,
					Type:                       model.CreditLedgerMembershipBonus,
					AmountMicrocredits:         code.AmountMicrocredits,
					AvailableDeltaMicrocredits: code.AmountMicrocredits,
					AvailableAfterMicrocredits: account.AvailableMicrocredits,
					ReservedAfterMicrocredits:  account.ReservedMicrocredits,
					RedeemCodeID:               code.ID,
					Note:                       note,
				}).Error; err != nil {
					return err
				}
			}

		default:
			if code.AmountMicrocredits <= 0 {
				return ErrRedeemCodeInvalid
			}
			query := tx.Model(&model.RedeemCode{}).Where("id = ? AND status = ?", code.ID, model.RedeemCodeUnused)
			if code.ExpiresAt != nil {
				query = query.Where("expires_at > ?", now)
			}
			updated := query.Updates(updates)
			if updated.Error != nil {
				return updated.Error
			}
			if updated.RowsAffected != 1 {
				return ErrRedeemCodeInvalid
			}
			balanceColumn := "available_microcredits"
			generalDelta := code.AmountMicrocredits
			note := "兑换码充值"
			switch allowedCapability {
			case model.RedeemCapabilityImage:
				balanceColumn = "image_available_microcredits"
				generalDelta = 0
				note = "兑换码充值（仅限图片）"
			case model.RedeemCapabilityVideo:
				balanceColumn = "video_available_microcredits"
				generalDelta = 0
				note = "兑换码充值（仅限视频）"
			}
			if err := tx.Model(&model.CreditAccount{}).Where("user_id = ?", userID).Updates(map[string]any{
				balanceColumn: gorm.Expr(balanceColumn+" + ?", code.AmountMicrocredits),
				"version":     gorm.Expr("version + 1"),
				"updated_at":  now,
			}).Error; err != nil {
				return err
			}
			if err := tx.First(&account, "user_id = ?", userID).Error; err != nil {
				return err
			}
			if err := tx.Create(&model.CreditLedgerEntry{
				ID:                         newRepositoryID(),
				UserID:                     userID,
				Type:                       model.CreditLedgerRedeem,
				AmountMicrocredits:         code.AmountMicrocredits,
				AvailableDeltaMicrocredits: generalDelta,
				AvailableAfterMicrocredits: account.AvailableMicrocredits,
				ReservedAfterMicrocredits:  account.ReservedMicrocredits,
				RedeemCodeID:               code.ID,
				Note:                       note,
			}).Error; err != nil {
				return err
			}
		}

		result.Account = &account
		result.Code = code
		result.BatchNote = batchNote
		result.AllowedCapability = allowedCapability
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
