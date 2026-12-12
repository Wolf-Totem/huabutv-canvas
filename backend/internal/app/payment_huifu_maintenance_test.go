package app

import (
	"context"
	"huabutv/backend/internal/payment"
	"testing"
)

func TestHuifuOfflineMaintenanceRequiresConfirmationAndPinnedClosingOrder(t *testing.T) {
	svc, order, db := huifuHostFixture(t, huifuReceiptProvider{})
	if _, err := svc.ReconcileLegacyHuifuOrder(context.Background(), order.ID, true); err == nil {
		t.Fatal("missing confirmation accepted")
	}
	t.Setenv("CANVAS_HUIFU_MAINTENANCE_CONFIRM", "verified-backup-no-workers")
	if _, err := svc.ReconcileLegacyHuifuOrder(context.Background(), order.ID, true); err == nil {
		t.Fatal("overseas order accepted as domestic legacy order")
	}
	var status string
	if err := db.Table("payment_orders").Select("status").Where("id = ?", order.ID).Scan(&status).Error; err != nil {
		t.Fatal(err)
	}
	if status != "closing" {
		t.Fatalf("rejected maintenance changed order: %s", status)
	}
}

func TestHuifuFailedTerminalEvidenceMustMatchOrderAmount(t *testing.T) {
	for _, amount := range []int64{999, 1000} {
		svc, order, _ := huifuHostFixture(t, huifuReceiptProvider{})
		_, err := svc.applyPaymentResult(order.ProviderID, payment.Result{MerchantOrderNo: order.MerchantOrderNo, AmountFen: amount, Currency: "CNY", Closed: true, ProviderStatus: "PAYMENT_FAILED_FINAL"})
		if (err == nil) != (amount == 1000) {
			t.Fatalf("amount=%d err=%v", amount, err)
		}
		stored, _ := svc.repo.PaymentOrder(order.ID)
		if (stored.Status == "closed") != (amount == 1000) {
			t.Fatalf("status=%s amount=%d", stored.Status, amount)
		}
	}
}

func TestHuifuFailedTerminalUsesSettlementSnapshot(t *testing.T) {
	for _, amount := range []int64{1000, 7200} {
		svc, order, db := huifuHostFixture(t, huifuReceiptProvider{})
		if err := db.Model(order).Updates(map[string]any{"currency": "USD", "charge_amount_fen": 7200, "charge_currency": "CNY"}).Error; err != nil {
			t.Fatal(err)
		}
		_, err := svc.applyPaymentResult(order.ProviderID, payment.Result{MerchantOrderNo: order.MerchantOrderNo, AmountFen: amount, Currency: "CNY", Closed: true, ProviderStatus: "PAYMENT_FAILED_FINAL"})
		if (err == nil) != (amount == 7200) {
			t.Fatalf("settlement mismatch: amount=%d err=%v", amount, err)
		}
	}
}
