package billing

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/configcenter"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
)

const (
	OrderReserved = "reserved"
	OrderSettled  = "settled"
	OrderRefunded = "refunded"
)

type Account struct {
	UserID                string    `json:"userId"`
	BalanceMicrocredits   int64     `json:"balanceMicrocredits"`
	FrozenMicrocredits    int64     `json:"frozenMicrocredits"`
	AvailableMicrocredits int64     `json:"availableMicrocredits"`
	UpdatedAt             time.Time `json:"updatedAt"`
}

type LedgerEntry struct {
	ID                string    `json:"id"`
	UserID            string    `json:"userId"`
	DeltaMicrocredits int64     `json:"deltaMicrocredits"`
	BalanceAfter      int64     `json:"balanceAfter"`
	Kind              string    `json:"kind"`
	RefID             string    `json:"refId"`
	Summary           string    `json:"summary"`
	CreatedAt         time.Time `json:"createdAt"`
}

type Order struct {
	ID                   string    `json:"id"`
	UserID               string    `json:"userId"`
	IdempotencyKey       string    `json:"idempotencyKey"`
	TaskID               string    `json:"taskId"`
	ReservedMicrocredits int64     `json:"reservedMicrocredits"`
	SettledMicrocredits  int64     `json:"settledMicrocredits"`
	Status               string    `json:"status"`
	Summary              string    `json:"summary"`
	CreatedAt            time.Time `json:"createdAt"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

type Service struct {
	db     *database.DB
	config *configcenter.Center
	locks  *kernel.KeyedLocker
}

func NewService(db *database.DB, config *configcenter.Center) *Service {
	return &Service{
		db:     db,
		config: config,
		locks:  kernel.NewKeyedLocker(),
	}
}

func (s *Service) Account(ctx context.Context, userID string) (*Account, error) {
	var acc Account
	err := s.db.QueryRow(ctx, `
		SELECT user_id, balance_microcredits, frozen_microcredits, updated_at
		FROM credit_accounts WHERE user_id = ?
	`, userID).Scan(&acc.UserID, &acc.BalanceMicrocredits, &acc.FrozenMicrocredits, &acc.UpdatedAt)
	if err == sql.ErrNoRows {
		now := time.Now().UTC()
		_, _ = s.db.Exec(ctx, `INSERT INTO credit_accounts(user_id, balance_microcredits, frozen_microcredits, updated_at) VALUES(?, 0, 0, ?) ON CONFLICT(user_id) DO NOTHING`, userID, now)
		return &Account{UserID: userID, UpdatedAt: now}, nil
	}
	if err != nil {
		return nil, kernel.Internal("查询账户余额失败", err)
	}
	acc.AvailableMicrocredits = acc.BalanceMicrocredits - acc.FrozenMicrocredits
	if acc.AvailableMicrocredits < 0 {
		acc.AvailableMicrocredits = 0
	}
	return &acc, nil
}

func (s *Service) ListLedger(ctx context.Context, userID string, limit, offset int) ([]LedgerEntry, int, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	var total int
	if err := s.db.QueryRow(ctx, `SELECT COUNT(*) FROM credit_ledger WHERE user_id = ?`, userID).Scan(&total); err != nil {
		return nil, 0, kernel.Internal("统计流水失败", err)
	}
	rows, err := s.db.Query(ctx, `
		SELECT id, user_id, delta_microcredits, balance_after, kind, ref_id, summary, created_at
		FROM credit_ledger WHERE user_id = ? ORDER BY created_at DESC LIMIT ? OFFSET ?
	`, userID, limit, offset)
	if err != nil {
		return nil, 0, kernel.Internal("查询积分流水失败", err)
	}
	defer rows.Close()
	var list []LedgerEntry
	for rows.Next() {
		var e LedgerEntry
		if err := rows.Scan(&e.ID, &e.UserID, &e.DeltaMicrocredits, &e.BalanceAfter, &e.Kind, &e.RefID, &e.Summary, &e.CreatedAt); err != nil {
			return nil, 0, kernel.Internal("解析流水失败", err)
		}
		list = append(list, e)
	}
	return list, total, nil
}

func (s *Service) Grant(ctx context.Context, userID string, deltaMicrocredits int64, kind, refID, summary string) (*Account, error) {
	if deltaMicrocredits == 0 {
		return s.Account(ctx, userID)
	}
	unlock := s.locks.Lock(userID)
	defer unlock()

	var result *Account
	err := s.db.WithTx(ctx, func(tx *database.Tx) error {
		now := time.Now().UTC()
		var bal, frozen int64
		err := tx.QueryRow(ctx, `SELECT balance_microcredits, frozen_microcredits FROM credit_accounts WHERE user_id = ?`, userID).Scan(&bal, &frozen)
		if err == sql.ErrNoRows {
			if _, err := tx.Exec(ctx, `INSERT INTO credit_accounts(user_id, balance_microcredits, frozen_microcredits, updated_at) VALUES(?, 0, 0, ?)`, userID, now); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		nextBal := bal + deltaMicrocredits
		if nextBal < frozen {
			return kernel.BadRequest("insufficient_balance", "可用积分不足，无法扣减")
		}
		if _, err := tx.Exec(ctx, `UPDATE credit_accounts SET balance_microcredits = ?, updated_at = ? WHERE user_id = ?`, nextBal, now, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO credit_ledger(id, user_id, delta_microcredits, balance_after, kind, ref_id, summary, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)
		`, kernel.NewID("ldg"), userID, deltaMicrocredits, nextBal, kind, refID, summary, now); err != nil {
			return err
		}
		result = &Account{
			UserID:                userID,
			BalanceMicrocredits:   nextBal,
			FrozenMicrocredits:    frozen,
			AvailableMicrocredits: nextBal - frozen,
			UpdatedAt:             now,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *Service) DailyCheckin(ctx context.Context, userID string) (*Account, int64, error) {
	snap, err := s.config.Snapshot(ctx)
	if err != nil {
		return nil, 0, kernel.Internal("读取配置失败", err)
	}
	if !snap.Billing.CreditsEnabled || snap.Billing.CheckinBonusMicrocredits <= 0 {
		return nil, 0, kernel.BadRequest("checkin_disabled", "当前未开启每日签到赠送")
	}
	unlock := s.locks.Lock(userID)
	defer unlock()

	bj := time.FixedZone("Asia/Shanghai", 8*3600)
	today := time.Now().In(bj).Format("2006-01-02")

	var lastDate string
	if err := s.db.QueryRow(ctx, `SELECT last_checkin_date FROM users WHERE id = ?`, userID).Scan(&lastDate); err != nil {
		return nil, 0, kernel.Internal("查询签到状态失败", err)
	}
	if lastDate == today {
		return nil, 0, kernel.Conflict("already_checked_in", "今天已经签到过啦，明天再来吧")
	}
	bonus := snap.Billing.CheckinBonusMicrocredits
	var acc *Account
	err = s.db.WithTx(ctx, func(tx *database.Tx) error {
		now := time.Now().UTC()
		if _, err := tx.Exec(ctx, `UPDATE users SET last_checkin_date = ?, updated_at = ? WHERE id = ?`, today, now, userID); err != nil {
			return err
		}
		var bal, frozen int64
		if err := tx.QueryRow(ctx, `SELECT balance_microcredits, frozen_microcredits FROM credit_accounts WHERE user_id = ?`, userID).Scan(&bal, &frozen); err == sql.ErrNoRows {
			_, _ = tx.Exec(ctx, `INSERT INTO credit_accounts(user_id, balance_microcredits, frozen_microcredits, updated_at) VALUES(?, 0, 0, ?)`, userID, now)
		} else if err != nil {
			return err
		}
		nextBal := bal + bonus
		if _, err := tx.Exec(ctx, `UPDATE credit_accounts SET balance_microcredits = ?, updated_at = ? WHERE user_id = ?`, nextBal, now, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO credit_ledger(id, user_id, delta_microcredits, balance_after, kind, ref_id, summary, created_at)
			VALUES(?, ?, ?, ?, 'checkin_bonus', ?, '每日签到奖励', ?)
		`, kernel.NewID("ldg"), userID, bonus, nextBal, today, now); err != nil {
			return err
		}
		acc = &Account{UserID: userID, BalanceMicrocredits: nextBal, FrozenMicrocredits: frozen, AvailableMicrocredits: nextBal - frozen, UpdatedAt: now}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	return acc, bonus, nil
}

// Reserve atomically freezes credits with strict IdempotencyKey deduplication (preventing double-charge).
func (s *Service) Reserve(ctx context.Context, userID, idempotencyKey, taskID string, amountMicrocredits int64, summary string) (*Order, bool, error) {
	if amountMicrocredits < 0 {
		return nil, false, kernel.BadRequest("invalid_amount", "扣费金额不能为负数")
	}
	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = "auto:" + kernel.NewID("ord")
	}
	unlock := s.locks.Lock(userID)
	defer unlock()

	var order Order
	var reused bool
	err := s.db.WithTx(ctx, func(tx *database.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT id, user_id, idempotency_key, task_id, reserved_microcredits, settled_microcredits, status, summary, created_at, updated_at
			FROM billing_orders WHERE user_id = ? AND idempotency_key = ?
		`, userID, idempotencyKey).Scan(
			&order.ID, &order.UserID, &order.IdempotencyKey, &order.TaskID,
			&order.ReservedMicrocredits, &order.SettledMicrocredits, &order.Status,
			&order.Summary, &order.CreatedAt, &order.UpdatedAt,
		)
		if err == nil {
			reused = true
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}

		now := time.Now().UTC()
		if amountMicrocredits > 0 {
			var bal, frozen int64
			if err := tx.QueryRow(ctx, `SELECT balance_microcredits, frozen_microcredits FROM credit_accounts WHERE user_id = ?`, userID).Scan(&bal, &frozen); err == sql.ErrNoRows {
				return kernel.BadRequest("insufficient_balance", "积分余额不足，请先充值或签到领取积分")
			} else if err != nil {
				return err
			}
			if bal-frozen < amountMicrocredits {
				return kernel.BadRequest("insufficient_balance", "可用积分不足，请先充值")
			}
			if _, err := tx.Exec(ctx, `UPDATE credit_accounts SET frozen_microcredits = ?, updated_at = ? WHERE user_id = ?`, frozen+amountMicrocredits, now, userID); err != nil {
				return err
			}
		}

		order = Order{
			ID:                   kernel.NewID("ord"),
			UserID:               userID,
			IdempotencyKey:       idempotencyKey,
			TaskID:               taskID,
			ReservedMicrocredits: amountMicrocredits,
			Status:               OrderReserved,
			Summary:              summary,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO billing_orders(id, user_id, idempotency_key, task_id, reserved_microcredits, settled_microcredits, status, summary, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, 0, ?, ?, ?, ?)
		`, order.ID, order.UserID, order.IdempotencyKey, order.TaskID, order.ReservedMicrocredits, order.Status, order.Summary, now, now)
		return err
	})
	if err != nil {
		return nil, false, err
	}
	return &order, reused, nil
}

// Settle deducts actual microcredits (capped to reserved or actual <= balance) and unfreezes remainder.
func (s *Service) Settle(ctx context.Context, userID, orderID string, actualMicrocredits int64) (*Order, error) {
	if orderID == "" {
		return nil, nil
	}
	unlock := s.locks.Lock(userID)
	defer unlock()

	var order Order
	err := s.db.WithTx(ctx, func(tx *database.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, user_id, idempotency_key, task_id, reserved_microcredits, settled_microcredits, status, summary, created_at, updated_at
			FROM billing_orders WHERE id = ? AND user_id = ?
		`, orderID, userID).Scan(
			&order.ID, &order.UserID, &order.IdempotencyKey, &order.TaskID,
			&order.ReservedMicrocredits, &order.SettledMicrocredits, &order.Status,
			&order.Summary, &order.CreatedAt, &order.UpdatedAt,
		); err != nil {
			return err
		}
		if order.Status != OrderReserved {
			return nil
		}
		if actualMicrocredits < 0 {
			actualMicrocredits = order.ReservedMicrocredits
		}
		now := time.Now().UTC()
		var bal, frozen int64
		if err := tx.QueryRow(ctx, `SELECT balance_microcredits, frozen_microcredits FROM credit_accounts WHERE user_id = ?`, userID).Scan(&bal, &frozen); err != nil {
			return err
		}
		nextFrozen := frozen - order.ReservedMicrocredits
		if nextFrozen < 0 {
			nextFrozen = 0
		}
		nextBal := bal - actualMicrocredits
		if nextBal < 0 {
			nextBal = 0
		}
		if _, err := tx.Exec(ctx, `UPDATE credit_accounts SET balance_microcredits = ?, frozen_microcredits = ?, updated_at = ? WHERE user_id = ?`, nextBal, nextFrozen, now, userID); err != nil {
			return err
		}
		if actualMicrocredits > 0 {
			if _, err := tx.Exec(ctx, `
				INSERT INTO credit_ledger(id, user_id, delta_microcredits, balance_after, kind, ref_id, summary, created_at)
				VALUES(?, ?, ?, ?, 'task_charge', ?, ?, ?)
			`, kernel.NewID("ldg"), userID, -actualMicrocredits, nextBal, order.ID, order.Summary, now); err != nil {
				return err
			}
		}
		order.SettledMicrocredits = actualMicrocredits
		order.Status = OrderSettled
		order.UpdatedAt = now
		_, err := tx.Exec(ctx, `UPDATE billing_orders SET settled_microcredits = ?, status = ?, updated_at = ? WHERE id = ?`, order.SettledMicrocredits, order.Status, now, order.ID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("结算账单失败: %w", err)
	}
	return &order, nil
}

// Refund releases reserved credits back to available balance on task failure or cancellation.
func (s *Service) Refund(ctx context.Context, userID, orderID, reason string) (*Order, error) {
	if orderID == "" {
		return nil, nil
	}
	unlock := s.locks.Lock(userID)
	defer unlock()

	var order Order
	err := s.db.WithTx(ctx, func(tx *database.Tx) error {
		if err := tx.QueryRow(ctx, `
			SELECT id, user_id, idempotency_key, task_id, reserved_microcredits, settled_microcredits, status, summary, created_at, updated_at
			FROM billing_orders WHERE id = ? AND user_id = ?
		`, orderID, userID).Scan(
			&order.ID, &order.UserID, &order.IdempotencyKey, &order.TaskID,
			&order.ReservedMicrocredits, &order.SettledMicrocredits, &order.Status,
			&order.Summary, &order.CreatedAt, &order.UpdatedAt,
		); err != nil {
			return err
		}
		if order.Status != OrderReserved {
			return nil
		}
		now := time.Now().UTC()
		if order.ReservedMicrocredits > 0 {
			var frozen int64
			if err := tx.QueryRow(ctx, `SELECT frozen_microcredits FROM credit_accounts WHERE user_id = ?`, userID).Scan(&frozen); err == nil {
				nextFrozen := frozen - order.ReservedMicrocredits
				if nextFrozen < 0 {
					nextFrozen = 0
				}
				if _, err := tx.Exec(ctx, `UPDATE credit_accounts SET frozen_microcredits = ?, updated_at = ? WHERE user_id = ?`, nextFrozen, now, userID); err != nil {
					return err
				}
			}
		}
		order.Status = OrderRefunded
		if reason != "" {
			order.Summary = order.Summary + "（已退回：" + reason + "）"
		}
		order.UpdatedAt = now
		_, err := tx.Exec(ctx, `UPDATE billing_orders SET status = ?, summary = ?, updated_at = ? WHERE id = ?`, order.Status, order.Summary, now, order.ID)
		return err
	})
	if err != nil {
		return nil, err
	}
	return &order, nil
}
