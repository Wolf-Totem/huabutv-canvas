package app

import (
	"context"
	"errors"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/payment"
	"huabutv/backend/internal/repository"
	_ "modernc.org/sqlite"
	"testing"
	"time"
)

type closingTestProvider struct {
	payment.Provider
	result     payment.Result
	closeCalls *int
	closeErr   error
	queryErr   error
	queryID    string
}

func (p closingTestProvider) Descriptor() payment.Descriptor { return payment.Descriptor{ID: "test"} }
func (p closingTestProvider) QueryOrder(context.Context, payment.Config, payment.QueryRequest) (payment.Result, error) {
	id := p.queryID
	if id == "" {
		id = "merchant"
	}
	return payment.Result{MerchantOrderNo: id, ProviderStatus: "P"}, p.queryErr
}
func (p closingTestProvider) CloseOrder(context.Context, payment.Config, payment.CloseRequest) (payment.Result, error) {
	if p.closeCalls != nil {
		(*p.closeCalls)++
	}
	return p.result, p.closeErr
}

func TestCancellationSurvivesProviderFailureWithoutInventingClosure(t *testing.T) {
	for _, tc := range []struct {
		name     string
		provider closingTestProvider
		wantErr  bool
	}{
		{"close refused", closingTestProvider{closeErr: errors.New("upstream refused close")}, false},
		{"query timeout", closingTestProvider{queryErr: errors.New("timeout")}, false},
		{"wrong merchant evidence", closingTestProvider{queryID: "other-order"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:" + newID() + "?mode=memory&cache=shared"}, &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			pool, _ := db.DB()
			t.Cleanup(func() { _ = pool.Close() })
			if err = db.AutoMigrate(&model.PaymentOrder{}, &model.PaymentProviderConfig{}); err != nil {
				t.Fatal(err)
			}
			config := model.PaymentProviderConfig{ID: "config", ProviderID: "test", PluginID: "plugin", Version: 1, ConfigCipher: "{}"}
			order := model.PaymentOrder{ID: "order", UserID: "user", MerchantOrderNo: "merchant", IdempotencyKey: "key", ProviderID: "test", PluginID: "plugin", ProviderConfigID: "config", ProviderConfigVersion: 1, Status: model.PaymentOrderPending, ExpiresAt: time.Now().Add(time.Hour)}
			if err = db.Create(&config).Error; err != nil {
				t.Fatal(err)
			}
			if err = db.Create(&order).Error; err != nil {
				t.Fatal(err)
			}
			registry, _ := payment.NewRegistry(tc.provider)
			svc := &Service{repo: repository.New(db), paymentRegistry: registry}
			view, err := svc.ClosePaymentOrder(context.Background(), &model.User{ID: "user"}, "order")
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			actual, _ := svc.repo.PaymentOrder("order")
			if actual.Status != model.PaymentOrderClosing || actual.ClosedAt != nil || actual.CreditedAt != nil {
				t.Fatalf("invented terminal state: %+v", actual)
			}
			if !tc.wantErr && (!view.CloseRetryPending || view.Checkout.Value != "") {
				t.Fatalf("retry/QR status: %+v", view)
			}
			before := actual.UpdatedAt
			if err = svc.repo.RestoreClosingPaymentOrder("order", "provider_error"); err != nil {
				t.Fatal(err)
			}
			actual, _ = svc.repo.PaymentOrder("order")
			if actual.Status != model.PaymentOrderClosing || actual.UpdatedAt.Before(before) {
				t.Fatal("retry resurrected order")
			}
			if err = db.Model(actual).Update("status", model.PaymentOrderCredited).Error; err != nil {
				t.Fatal(err)
			}
			if err = svc.repo.RestoreClosingPaymentOrder("order", "late"); err != nil {
				t.Fatal(err)
			}
			actual, _ = svc.repo.PaymentOrder("order")
			if actual.Status != model.PaymentOrderCredited {
				t.Fatal("retry overwrote credited")
			}
		})
	}
}

func TestClosePaymentOrderRequiresTerminalProviderEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result payment.Result
		want   model.PaymentOrderStatus
	}{
		{"processing", payment.Result{MerchantOrderNo: "merchant", ProviderStatus: "CLOSE_PENDING"}, model.PaymentOrderClosing},
		{"confirmed", payment.Result{MerchantOrderNo: "merchant", ProviderStatus: "S", Closed: true}, model.PaymentOrderClosed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: "file:" + newID() + "?mode=memory&cache=shared"}, &gorm.Config{})
			if err != nil {
				t.Fatal(err)
			}
			pool, _ := db.DB()
			t.Cleanup(func() { _ = pool.Close() })
			if err = db.AutoMigrate(&model.PaymentOrder{}, &model.PaymentProviderConfig{}); err != nil {
				t.Fatal(err)
			}
			config := model.PaymentProviderConfig{ID: "config", ProviderID: "test", PluginID: "plugin", PluginVersion: "1.0.0", Version: 1, ConfigCipher: "{}"}
			order := model.PaymentOrder{ID: "order", UserID: "user", MerchantOrderNo: "merchant", IdempotencyKey: "key", ProviderID: "test", PluginID: "plugin", PluginVersion: "1.0.0", ProviderConfigID: "config", ProviderConfigVersion: 1, Status: model.PaymentOrderPending, ExpiresAt: time.Now().Add(time.Hour)}
			if err = db.Create(&config).Error; err != nil {
				t.Fatal(err)
			}
			if err = db.Create(&order).Error; err != nil {
				t.Fatal(err)
			}
			registry, err := payment.NewRegistry(closingTestProvider{result: tc.result})
			if err != nil {
				t.Fatal(err)
			}
			svc := &Service{repo: repository.New(db), paymentRegistry: registry}
			if err = svc.closePaymentOrder(context.Background(), &order); err != nil {
				t.Fatal(err)
			}
			actual, err := svc.repo.PaymentOrder(order.ID)
			if err != nil || actual.Status != tc.want {
				t.Fatalf("order=%+v err=%v", actual, err)
			}
			if tc.want == model.PaymentOrderClosing && actual.ClosedAt != nil {
				t.Fatal("processing order has a closed timestamp")
			}
			if tc.want == model.PaymentOrderClosing {
				before := actual.UpdatedAt
				if err = svc.repo.RecordPaymentQuery(order.ID, "P"); err != nil {
					t.Fatal(err)
				}
				actual, _ = svc.repo.PaymentOrder(order.ID)
				if !actual.UpdatedAt.Equal(before) {
					t.Fatal("polling postponed the close retry")
				}
				// Subsequent user/admin cancellation must query rather than close again.
				calls := 0
				noClose, _ := payment.NewRegistry(closingTestProvider{closeCalls: &calls})
				svc.paymentRegistry = noClose
				v, err := svc.ClosePaymentOrder(context.Background(), &model.User{ID: "user"}, order.ID)
				if err != nil || v.Status != model.PaymentOrderClosing {
					t.Fatalf("repeat cancel: %v %v", v, err)
				}
				if calls != 0 {
					t.Fatal("repeat cancel called the provider close again")
				}
			}
			if err = db.Model(&order).Update("status", model.PaymentOrderCredited).Error; err != nil {
				t.Fatal(err)
			}
			if err = svc.repo.MarkPaymentOrderClosing(order.ID, "late"); err != nil {
				t.Fatal(err)
			}
			actual, _ = svc.repo.PaymentOrder(order.ID)
			if actual.Status != model.PaymentOrderCredited {
				t.Fatal("late close overwrote a credited order")
			}
		})
	}
}
