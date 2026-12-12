package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	huifu "huabutv/backend/extensions/payment-huifu"
	"huabutv/backend/extensions/paymentmeta"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/payment"
	"huabutv/backend/internal/protocol"
	"huabutv/backend/internal/repository"
	_ "modernc.org/sqlite"
)

type huifuReceiptProvider struct {
	payment.Provider
	reject     bool
	query      func(payment.QueryRequest) (payment.Result, error)
	receipt    *payment.Notification
	providerID string
}

func (p huifuReceiptProvider) Descriptor() payment.Descriptor {
	id := p.providerID
	if id == "" {
		id = paymentmeta.OverseasProvider
	}
	return payment.Descriptor{ID: id, PluginID: "huabu-payment-huifu-overseas", PluginVersion: "1.0.0", NotificationSuccess: payment.NotificationResponse{Status: 200, ContentType: "text/plain", Body: "static-ok"}}
}
func (p huifuReceiptProvider) VerifyNotification(context.Context, payment.Config, http.Header, []byte) (payment.Notification, error) {
	if p.reject {
		return payment.Notification{}, errors.New("bad signature")
	}
	if p.receipt != nil {
		return *p.receipt, nil
	}
	return payment.Notification{EventID: "hf:S", Result: payment.Result{MerchantOrderNo: "merchant", AmountFen: 1000, Currency: "CNY", Paid: true}}, nil
}
func (p huifuReceiptProvider) QueryOrder(_ context.Context, _ payment.Config, request payment.QueryRequest) (payment.Result, error) {
	return p.query(request)
}

func huifuHostFixture(t *testing.T, p huifuReceiptProvider) (*Service, *model.PaymentOrder, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:" + newID() + "?mode=memory&cache=shared"}, &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	pool, _ := db.DB()
	t.Cleanup(func() { _ = pool.Close() })
	if err = db.AutoMigrate(&model.PaymentOrder{}, &model.PaymentProviderConfig{}, &model.PaymentNotification{}); err != nil {
		t.Fatal(err)
	}
	config := model.PaymentProviderConfig{ID: "config", ProviderID: p.Descriptor().ID, PluginID: "huabu-payment-huifu-overseas", PluginVersion: "1.0.0", Version: 1, ConfigCipher: "{}"}
	order := model.PaymentOrder{ID: "order", UserID: "user", MerchantOrderNo: "merchant", IdempotencyKey: "key", ProviderID: config.ProviderID, PluginID: config.PluginID, PluginVersion: config.PluginVersion, ProviderConfigID: config.ID, ProviderConfigVersion: 1, Status: model.PaymentOrderClosing, AmountFen: 1000, Currency: "CNY", CreatedAt: time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC), ExpiresAt: time.Now().Add(time.Hour)}
	order.ChargeAmountFen, order.ChargeCurrency = order.AmountFen, order.Currency
	if err = db.Create(&config).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	registry, _ := payment.NewRegistry(p)
	dataDir := t.TempDir()
	// This fixture tests notification persistence, not platform directory fsync.
	if err = os.WriteFile(filepath.Join(dataDir, ".settings-key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	return &Service{repo: repository.New(db), paymentRegistry: registry, dataDir: dataDir}, &order, db
}

func TestHuifuACKRequiresVerifiedPersistentReceipt(t *testing.T) {
	for _, tc := range []struct {
		name                        string
		badSign, badConfig, noInbox bool
	}{
		{"valid", false, false, false}, {"invalid signature", true, false, false}, {"wrong config", false, true, false}, {"storage failure", false, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, _, db := huifuHostFixture(t, huifuReceiptProvider{reject: tc.badSign})
			if tc.noInbox {
				if err := db.Migrator().DropTable(&model.PaymentNotification{}); err != nil {
					t.Fatal(err)
				}
			}
			config := "config"
			if tc.badConfig {
				config = "wrong"
			}
			status, _, body, err := svc.AcceptPaymentNotificationResponse(context.Background(), paymentmeta.OverseasProvider, config, http.Header{}, []byte("signed-notification"))
			if tc.badSign || tc.badConfig || tc.noInbox {
				if err == nil || body != "" {
					t.Fatalf("unsafe ACK status=%d body=%s err=%v", status, body, err)
				}
				return
			}
			if err != nil || status != 200 || body != "RECV_ORD_ID_merchant" {
				t.Fatalf("status=%d body=%s err=%v", status, body, err)
			}
			_, _, again, err := svc.AcceptPaymentNotificationResponse(context.Background(), paymentmeta.OverseasProvider, config, http.Header{}, []byte("signed-notification"))
			if err != nil || again != body {
				t.Fatal("duplicate ACK changed")
			}
			var count int64
			if err = db.Model(&model.PaymentNotification{}).Count(&count).Error; err != nil || count != 1 {
				t.Fatalf("inbox=%d err=%v", count, err)
			}
		})
	}
}

func TestClosingHostQueryCarriesLegacyDateAndConsumesClosure(t *testing.T) {
	called := false
	p := huifuReceiptProvider{query: func(request payment.QueryRequest) (payment.Result, error) {
		called = true
		if !request.Closing || request.CreatedAt.Format("20060102") != "20261101" {
			t.Errorf("lost date/closing context: %+v", request)
		}
		return payment.Result{MerchantOrderNo: "merchant", Closed: true, ProviderStatus: "CLOSE_CONFIRMED"}, nil
	}}
	svc, order, _ := huifuHostFixture(t, p)
	if err := svc.queryPaymentOrder(context.Background(), order); err != nil {
		t.Fatal(err)
	}
	stored, err := svc.repo.PaymentOrder(order.ID)
	if err != nil || !called || stored.Status != model.PaymentOrderClosed || stored.ClosedAt == nil {
		t.Fatalf("order=%+v err=%v", stored, err)
	}
}

func TestHuifuReceiptCreditsOnceAndRejectsInvalidPaymentEvidence(t *testing.T) {
	for _, tc := range []struct {
		name, currency, trade string
		amount                int64
		valid                 bool
	}{
		{"valid", "CNY", "hf-trade", 1000, true},
		{"amount mismatch", "CNY", "hf-trade", 999, false},
		{"currency mismatch", "USD", "hf-trade", 1000, false},
		{"missing trade number", "CNY", "", 1000, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receipt := payment.Notification{EventID: "hf:S", Result: payment.Result{MerchantOrderNo: "merchant", AmountFen: tc.amount, Currency: tc.currency, ProviderTradeNo: tc.trade, Paid: true}}
			svc, order, db := huifuHostFixture(t, huifuReceiptProvider{receipt: &receipt})
			if err := db.AutoMigrate(&model.CreditAccount{}, &model.CreditLedgerEntry{}, &model.ReferralBinding{}); err != nil {
				t.Fatal(err)
			}
			if err := db.Model(order).Update("credits_microcredits", 10000000).Error; err != nil {
				t.Fatal(err)
			}
			for i := 0; i < 2; i++ {
				_, _, body, err := svc.AcceptPaymentNotificationResponse(context.Background(), paymentmeta.OverseasProvider, "config", http.Header{}, []byte("signed-notification"))
				if err != nil || body != "RECV_ORD_ID_merchant" {
					t.Fatalf("durable ACK body=%s err=%v", body, err)
				}
			}
			stored, err := svc.repo.PaymentOrder(order.ID)
			if err != nil {
				t.Fatal(err)
			}
			var ledger int64
			if err := db.Model(&model.CreditLedgerEntry{}).Count(&ledger).Error; err != nil {
				t.Fatal(err)
			}
			if tc.valid {
				var account model.CreditAccount
				if err := db.First(&account, "user_id = ?", order.UserID).Error; err != nil {
					t.Fatal(err)
				}
				if stored.Status != model.PaymentOrderCredited || ledger != 1 || account.AvailableMicrocredits != 10000000 {
					t.Fatalf("duplicate or missing credit: status=%s ledger=%d balance=%d", stored.Status, ledger, account.AvailableMicrocredits)
				}
				// A late successful close must not undo an already credited payment.
				if _, err := svc.applyPaymentResult(order.ProviderID, payment.Result{MerchantOrderNo: order.MerchantOrderNo, Closed: true}); err != nil {
					t.Fatal(err)
				}
				stored, _ = svc.repo.PaymentOrder(order.ID)
				if stored.Status != model.PaymentOrderCredited {
					t.Fatal("late close overwrote payment")
				}
			} else {
				if ledger != 0 || stored.Status == model.PaymentOrderCredited {
					t.Fatal("invalid evidence credited")
				}
				var inbox model.PaymentNotification
				if err := db.First(&inbox).Error; err != nil || inbox.Status != model.PaymentNotificationFailed {
					t.Fatalf("invalid evidence not retained for review: %+v %v", inbox, err)
				}
			}
		})
	}
}

func TestHuifuACKLeavesOtherProvidersUnchanged(t *testing.T) {
	svc, _, _ := huifuHostFixture(t, huifuReceiptProvider{providerID: "other-payment"})
	status, contentType, body, err := svc.AcceptPaymentNotificationResponse(context.Background(), "other-payment", "config", http.Header{}, []byte("signed-notification"))
	if err != nil || status != 200 || contentType != "text/plain" || body != "static-ok" {
		t.Fatalf("other ACK changed: %d %s %s %v", status, contentType, body, err)
	}
}

func TestHuifuManifestContractMatchesProviders(t *testing.T) {
	for _, tc := range []struct {
		folder     string
		descriptor payment.Descriptor
	}{
		{"plugin", huifu.NewHuifuJspayProvider(nil).Descriptor()},
		{"plugin-overseas", huifu.NewHuifuOverseasProvider(nil).Descriptor()},
	} {
		t.Run(tc.folder, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("..", "..", "extensions", "payment-huifu", tc.folder, "manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			var manifest protocol.Manifest
			if err = json.Unmarshal(raw, &manifest); err != nil {
				t.Fatal(err)
			}
			if err = protocol.ValidateManifest(manifest); err != nil {
				t.Fatal(err)
			}
			if manifest.Metadata.ID != tc.descriptor.PluginID || manifest.Metadata.Version != tc.descriptor.PluginVersion || len(manifest.Contributes.PaymentProviders) != 1 || manifest.Contributes.PaymentProviders[0].ID != tc.descriptor.ID {
				t.Fatal("manifest and executable disagree")
			}
			if tc.folder == "plugin-overseas" {
				secret, modes := false, false
				for _, field := range manifest.Configuration.Fields {
					if field.Name == "httpProxy" {
						secret = field.Secret
					}
					if field.Name == "deploymentMode" {
						modes = len(field.Values) == 2 && field.Default == "海外中转"
					}
				}
				if !secret || !modes {
					t.Fatal("overseas mode or encrypted proxy config missing")
				}
			}
		})
	}
}
