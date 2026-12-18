package app

import (
	"path/filepath"
	"testing"
	"time"

	"huabutv/backend/internal/database"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"
)

func TestRedeemStorageAndMembershipRewards(t *testing.T) {
	db, err := database.Open(database.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "redeem-rewards-app.db")})
	if err != nil {
		t.Fatal(err)
	}
	if sqlDB, err := db.DB(); err == nil {
		sqlDB.SetMaxOpenConns(1)
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(db), t.TempDir())
	if err := svc.EnsureDefaultUserGroup(); err != nil {
		t.Fatal(err)
	}
	admin := &model.User{ID: "admin-redeem", Username: "admin-redeem", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	user := &model.User{ID: "user-redeem", Username: "user-redeem", Role: model.UserRoleUser, Status: model.UserStatusActive, UserGroup: "default"}
	vipGroup := &model.UserGroup{ID: "grp-vip", Code: "vip", Name: "VIP 会员", RatioBasisPoints: 8000, SortOrder: 10}
	for _, rec := range []any{admin, user, vipGroup} {
		if err := db.Create(rec).Error; err != nil {
			t.Fatal(err)
		}
	}

	// 1. Storage redeem code (100 GB, 90 days)
	const hundredGB = int64(100) * 1024 * 1024 * 1024
	storageBatch, err := svc.AdminCreateRedeemBatch(admin, CreateRedeemBatchRequest{
		Kind:                model.RedeemKindStorage,
		StorageBytes:        hundredGB,
		StorageDurationDays: 90,
		Count:               2,
		Note:                "100G 季度扩容卡",
	})
	if err != nil {
		t.Fatalf("create storage batch: %v", err)
	}
	if storageBatch.Batch.Kind != model.RedeemKindStorage || storageBatch.Batch.StorageBytes != hundredGB || storageBatch.Batch.StorageDurationDays != 90 {
		t.Fatalf("unexpected storage batch: %+v", storageBatch.Batch)
	}
	storageRes, err := svc.RedeemCode(user, storageBatch.Codes[0], "127.0.0.1")
	if err != nil {
		t.Fatalf("redeem storage code: %v", err)
	}
	if storageRes.Reward.Kind != model.RedeemKindStorage || storageRes.Reward.StorageBytes != hundredGB || storageRes.Reward.StorageDurationDays != 90 {
		t.Fatalf("unexpected storage reward: %+v", storageRes.Reward)
	}
	totalGranted, nextExpiry, err := svc.repo.UserStorageGrantSummary(user.ID, time.Now())
	if err != nil || totalGranted != hundredGB || nextExpiry == nil {
		t.Fatalf("storage grant summary = %d, %v, %v", totalGranted, nextExpiry, err)
	}

	// 2. Membership redeem code (30 days VIP + 50 bonus credits) stacked twice -> 60 days total
	bonus := 50 * CreditScale
	memberBatch, err := svc.AdminCreateRedeemBatch(admin, CreateRedeemBatchRequest{
		Kind:               model.RedeemKindMembership,
		MembershipGroup:    "vip",
		MembershipDays:     30,
		AmountMicrocredits: bonus,
		Count:              2,
		Note:               "VIP 月卡（送 50 积分）",
	})
	if err != nil {
		t.Fatalf("create membership batch: %v", err)
	}
	firstMember, err := svc.RedeemCode(user, memberBatch.Codes[0], "127.0.0.1")
	if err != nil {
		t.Fatalf("redeem first membership: %v", err)
	}
	if firstMember.Reward.Kind != model.RedeemKindMembership || firstMember.Reward.MembershipGroup != "vip" || firstMember.Reward.MembershipGroupName != "VIP 会员" || firstMember.Reward.MembershipDays != 30 || firstMember.Reward.AmountMicrocredits != bonus {
		t.Fatalf("unexpected membership reward: %+v", firstMember.Reward)
	}
	if firstMember.Account.AvailableMicrocredits != bonus {
		t.Fatalf("bonus credits = %d, want %d", firstMember.Account.AvailableMicrocredits, bonus)
	}
	secondMember, err := svc.RedeemCode(user, memberBatch.Codes[1], "127.0.0.1")
	if err != nil {
		t.Fatalf("redeem second membership: %v", err)
	}
	if secondMember.Account.AvailableMicrocredits != 2*bonus {
		t.Fatalf("stacked bonus credits = %d, want %d", secondMember.Account.AvailableMicrocredits, 2*bonus)
	}
	if secondMember.Reward.MembershipStartsAt == nil || firstMember.Reward.MembershipEndsAt == nil || !secondMember.Reward.MembershipStartsAt.Equal(*firstMember.Reward.MembershipEndsAt) {
		t.Fatalf("second period did not chain cleanly: first=%v..%v second=%v..%v", firstMember.Reward.MembershipStartsAt, firstMember.Reward.MembershipEndsAt, secondMember.Reward.MembershipStartsAt, secondMember.Reward.MembershipEndsAt)
	}

	// Verify MembershipStatus & effectiveMembershipGroup recognize redeemed membership!
	var reloaded model.User
	if err := db.First(&reloaded, "id = ?", user.ID).Error; err != nil {
		t.Fatal(err)
	}
	status, err := svc.MembershipStatus(&reloaded)
	if err != nil || len(status.Periods) != 2 {
		t.Fatalf("MembershipStatus = %+v, err=%v", status, err)
	}
	resolved, until, err := svc.effectiveMembershipGroup(&reloaded, time.Now())
	if err != nil || resolved == nil || resolved.Code != "vip" || until == nil {
		t.Fatalf("effectiveMembershipGroup = %+v, %v, %v", resolved, until, err)
	}

	// 3. Reject unknown group & check onlinePayment feature flag blocks online order creation
	if _, err := svc.AdminCreateRedeemBatch(admin, CreateRedeemBatchRequest{
		Kind: model.RedeemKindMembership, MembershipGroup: "non-existent", MembershipDays: 30, Count: 1,
	}); err == nil {
		t.Fatal("expected error for non-existent membership group")
	}
	flags, err := svc.FeatureAvailability()
	if err != nil {
		t.Fatal(err)
	}
	nextFlags := flags.FeatureAvailability
	nextFlags.OnlinePaymentEnabled = false
	if _, err := svc.UpdateFeatureAvailability(admin, nextFlags); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.CreatePaymentOrder(t.Context(), user, CreatePaymentOrderRequest{IdempotencyKey: "k1", ProductID: "p1", ProviderID: "huifu"}); err == nil {
		t.Fatal("expected CreatePaymentOrder to be rejected when onlinePaymentEnabled=false")
	}
}
