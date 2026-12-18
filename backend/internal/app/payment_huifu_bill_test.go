package app

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"huabutv/backend/extensions/paymentmeta"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/payment"
)

type billRecoveryProvider struct {
	payment.Provider
	query func(payment.Config, payment.QueryRequest) (payment.Result, error)
}

func (p billRecoveryProvider) Descriptor() payment.Descriptor {
	return huifuReceiptProvider{}.Descriptor()
}
func (p billRecoveryProvider) QueryOrder(_ context.Context, cfg payment.Config, req payment.QueryRequest) (payment.Result, error) {
	return p.query(cfg, req)
}

func TestHuifuReconciliationUsesSavedConfigAndCreditsOnce(t *testing.T) {
	svc, order, db := huifuHostFixture(t, huifuReceiptProvider{})
	if err := db.AutoMigrate(&model.CreditAccount{}, &model.CreditLedgerEntry{}, &model.ReferralBinding{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Model(order).Update("credits_microcredits", 10000000).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.PaymentProviderConfig{}).Where("id = ?", "config").Update("config_cipher", `{"huifuId":"saved-merchant"}`).Error; err != nil {
		t.Fatal(err)
	}
	queries := 0
	provider := billRecoveryProvider{query: func(cfg payment.Config, req payment.QueryRequest) (payment.Result, error) {
		queries++
		if cfg["huifuId"] != "saved-merchant" || req.CreatedAt.IsZero() || !req.Closing {
			t.Fatalf("lost saved context: %+v", req)
		}
		return payment.Result{MerchantOrderNo: order.MerchantOrderNo, ProviderTradeNo: "trade-" + order.ID, AmountFen: order.ChargeAmountFen, Currency: order.ChargeCurrency, Paid: true}, nil
	}}
	svc.paymentRegistry, _ = payment.NewRegistry(provider)
	bill := []payment.BillRecord{{MerchantOrderNo: order.MerchantOrderNo, ProviderTradeNo: "trade-" + order.ID, AmountFen: order.ChargeAmountFen, Currency: "CNY", PaidAt: time.Now()}}
	run := &model.PaymentReconciliationRun{ID: "run", ProviderID: order.ProviderID}
	for i := 0; i < 2; i++ {
		items := paymentReconciliationBillItems(run, bill, nil)
		if len(items) != 1 {
			t.Fatalf("items=%+v", items)
		}
		if err := svc.checkPaymentReconciliationItem(context.Background(), svc.repo, &items[0]); err != nil {
			t.Fatalf("checkPaymentReconciliationItem err=%v", err)
		}
		if items[0].Result != model.PaymentReconciliationRecovered && items[0].Result != model.PaymentReconciliationMatched {
			t.Fatalf("unexpected item result: %+v", items[0])
		}
	}
	var ledgers int64
	if err := db.Model(&model.CreditLedgerEntry{}).Count(&ledgers).Error; err != nil {
		t.Fatal(err)
	}
	account, err := svc.repo.CreditAccount(order.UserID)
	if err != nil || account.AvailableMicrocredits != 10000000 || queries != 1 || ledgers != 1 {
		t.Fatalf("unexpected reconciliation: account=%+v queries=%d ledgers=%d err=%v", account, queries, ledgers, err)
	}
}

func TestHuifuBillFiltersOnlyProvenSiblingMerchantOrders(t *testing.T) {
	for _, tc := range []struct {
		name, merchant string
		inconsistent   bool
		want           int
	}{
		{"same merchant", "merchant", false, 2},
		{"another merchant", "different", false, 3},
		{"missing merchant", "", false, 3},
		{"inconsistent snapshot", "merchant", true, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, order, db := huifuHostFixture(t, huifuReceiptProvider{})
			cfg := payment.Config{"huifuId": tc.merchant, "sysId": "sys", "productId": "product"}
			encoded, _ := json.Marshal(cfg)
			if err := db.Model(&model.PaymentProviderConfig{}).Where("id = ?", "config").Update("config_cipher", string(encoded)).Error; err != nil {
				t.Fatal(err)
			}
			if tc.inconsistent {
				if err := db.Model(order).Update("provider_config_version", 9).Error; err != nil {
					t.Fatal(err)
				}
			}
			own := *order
			own.ID, own.MerchantOrderNo, own.ProviderID, own.IdempotencyKey = "domestic", "own", "huifu-aggregate-native", "own-key"
			if err := db.Create(&own).Error; err != nil {
				t.Fatal(err)
			}
			records := []payment.BillRecord{{MerchantOrderNo: "merchant"}, {MerchantOrderNo: "own"}, {MerchantOrderNo: "unknown"}}
			rows, err := svc.filterHuifuBillRecords(own.ProviderID, payment.Config{"huifuId": "merchant", "sysId": "sys", "productId": "product"}, records)
			if err != nil || len(rows) != tc.want {
				t.Fatalf("rows=%+v err=%v", rows, err)
			}
			rows, err = svc.filterHuifuBillRecords("another-provider", cfg, records)
			if err != nil || len(rows) != 3 {
				t.Fatal("changed unrelated provider bill")
			}
		})
	}
}

func TestHuifuReconciliationNeverGrantsFromBillWithoutMatchingSignedQuery(t *testing.T) {
	for _, kind := range []string{"signature", "wrong amount", "wrong trade", "unpaid", "wrong config"} {
		t.Run(kind, func(t *testing.T) {
			svc, order, db := huifuHostFixture(t, huifuReceiptProvider{})
			if kind == "wrong config" {
				db.Model(order).Update("provider_config_version", 9)
			}
			provider := billRecoveryProvider{query: func(payment.Config, payment.QueryRequest) (payment.Result, error) {
				result := payment.Result{MerchantOrderNo: order.MerchantOrderNo, ProviderTradeNo: "trade", AmountFen: 1000, Currency: "CNY", Paid: true}
				switch kind {
				case "signature":
					return payment.Result{}, errors.New("invalid signature")
				case "wrong amount":
					result.AmountFen--
				case "wrong trade":
					result.ProviderTradeNo = "other"
				case "unpaid":
					result.Paid = false
				}
				return result, nil
			}}
			svc.paymentRegistry, _ = payment.NewRegistry(provider)
			run := &model.PaymentReconciliationRun{ID: "run", ProviderID: paymentmeta.OverseasProvider}
			items := paymentReconciliationBillItems(run, []payment.BillRecord{{MerchantOrderNo: order.MerchantOrderNo, ProviderTradeNo: "trade", AmountFen: 1000, Currency: "CNY", PaidAt: time.Now()}}, nil)
			if len(items) != 1 {
				t.Fatalf("items=%+v", items)
			}
			if err := svc.checkPaymentReconciliationItem(context.Background(), svc.repo, &items[0]); err != nil {
				t.Fatalf("checkPaymentReconciliationItem err=%v", err)
			}
			if items[0].Result == model.PaymentReconciliationRecovered || items[0].Result == model.PaymentReconciliationMatched || items[0].Resolved {
				t.Fatalf("expected non-granted result, got %+v", items[0])
			}
			actual, _ := svc.repo.PaymentOrder(order.ID)
			if actual.Status != model.PaymentOrderClosing || actual.CreditedAt != nil {
				t.Fatal("bill granted without signed confirmation")
			}
		})
	}
}
