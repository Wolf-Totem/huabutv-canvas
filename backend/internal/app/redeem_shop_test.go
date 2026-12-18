package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"huabutv/backend/internal/database"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/platform"
	"huabutv/backend/internal/repository"
)

func TestRedeemShopCatalogOrderAndAutoRedeem(t *testing.T) {
	var catHits atomic.Int32
	var paid atomic.Bool
	var deliveredCode string

	var srv *httptest.Server
	srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/pay/qr-test" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<script>var qr = "weixin://wxpay/bizpayurl?pr=mockqr123";</script>`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/shopApi/Shop/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": map[string]any{"nickname": "兑换码购买"},
			})
		case "/shopApi/Shop/getUserChannel":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": []map[string]any{
					{"id": 1, "name": "支付宝电脑收款", "show_name": "支付宝", "code": "AlipayPc", "status": 1, "paytype": map[string]any{"name": "支付宝扫码"}},
					{"id": 4, "name": "微信Native", "show_name": "微信", "code": "WeixinNative", "status": 1, "paytype": map[string]any{"name": "微信扫码"}},
				},
			})
		case "/shopApi/Shop/categoryList":
			catHits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": []map[string]any{
					{"id": 0, "name": "全部", "goods_count": 2},
					{"id": 226077, "name": "100元", "goods_count": 1},
					{"id": 226089, "name": "10元", "goods_count": 1},
				},
			})
		case "/shopApi/Shop/goodsList":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": map[string]any{
					"total": 2,
					"list": []map[string]any{
						{
							"goods_key": "97lyob", "name": "10 积分卡", "price": "10.00", "market_price": 0,
							"description": "<p>秒发 <b>32位</b> 卡密</p>", "contact_format": "any",
							"category": map[string]any{"id": 226089, "name": "10元"},
							"extend":   map[string]any{"stock_count": 179, "show_stock_type": 0, "limit_count": 1},
						},
						{
							"goods_key": "h4g5h5", "name": "100 会员月卡", "price": 100, "market_price": 120,
							"description": "", "contact_format": "any",
							"category": map[string]any{"id": 226077, "name": "100元"},
							"extend":   map[string]any{"stock_count": 0, "show_stock_type": 0, "limit_count": 1},
						},
					},
				},
			})
		case "/shopApi/Pay/order":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": map[string]any{
					"trade_no":     "WZ202612180001",
					"total_amount": 10,
					"payurl":       srv.URL + "/pay/qr-test",
				},
			})
		case "/shopApi/Pay/query":
			if paid.Load() {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 1, "msg": "已支付"})
			} else {
				_ = json.NewEncoder(w).Encode(map[string]any{"code": 0, "msg": "未支付"})
			}
		case "/shopApi/Order/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": map[string]any{
					"trade_no": "WZ202612180001",
					"status":   1,
					"response": map[string]any{
						"cards": []string{"卡密：" + deliveredCode, "EXT-NON-LOCAL-CARD-001"},
					},
				},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	db, err := database.Open(database.Config{Driver: "sqlite", DSN: filepath.Join(t.TempDir(), "redeem-shop.db")})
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
	dataDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dataDir, ".settings-key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := New(repository.New(db), dataDir)
	svc.redeemShopClient = srv.Client()

	admin := &model.User{ID: "admin-shop", Username: "admin-shop", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	buyer := &model.User{ID: "buyer-shop", Username: "buyer-shop", Email: "buyer@example.com", Role: model.UserRoleUser, Status: model.UserStatusActive}
	other := &model.User{ID: "other-shop", Username: "other-shop", Role: model.UserRoleUser, Status: model.UserStatusActive}
	for _, u := range []*model.User{admin, buyer, other} {
		if err := db.Create(u).Error; err != nil {
			t.Fatal(err)
		}
	}

	// Create a real local credits redeem code that wzyp.cn mock will deliver upon payment
	batchRes, err := svc.AdminCreateRedeemBatch(admin, CreateRedeemBatchRequest{
		Kind:               model.RedeemKindCredits,
		AmountMicrocredits: 10 * CreditScale,
		Count:              1,
		Note:               "10 积分卡测试",
	})
	if err != nil {
		t.Fatal(err)
	}
	deliveredCode = batchRes.Codes[0]

	rawAppearance, _ := json.Marshal(map[string]any{"redeemPurchaseUrl": srv.URL + "/shop/9FSLSKTX"})
	if err := db.Create(&model.SystemSetting{Key: "appearance", ValueJSON: string(rawAppearance)}).Error; err != nil {
		t.Fatal(err)
	}

	// Default feature flag disables redeemShop storefront while preserving configured URL
	if _, err := svc.RedeemShopCatalog(context.Background(), false); err == nil {
		t.Fatal("expected RedeemShopCatalog to be forbidden when redeemShopEnabled=false")
	}
	if _, err := svc.CreateRedeemShopOrder(context.Background(), buyer, CreateRedeemShopOrderRequest{
		GoodsKey: "97lyob", Quantity: 1, ChannelID: 1,
	}, "127.0.0.1"); err == nil {
		t.Fatal("expected CreateRedeemShopOrder to be forbidden when redeemShopEnabled=false")
	}

	// Enable redeemShop independently while leaving onlinePaymentEnabled untouched
	flags := platform.DefaultFeatureAvailability()
	flags.RedeemShopEnabled = true
	if _, err := svc.UpdateFeatureAvailability(admin, flags); err != nil {
		t.Fatal(err)
	}

	// SSRF & URL parser checks
	if _, err := parseWzypShopURL("https://127.0.0.1/shop/9FSLSKTX", false); err == nil {
		t.Fatal("expected loopback shop URL to be rejected")
	}

	// 1. Catalog + Channels + Cache + ForceRefresh
	catalog, err := svc.RedeemShopCatalog(context.Background(), false)
	if err != nil {
		t.Fatalf("RedeemShopCatalog(1): %v", err)
	}
	if !catalog.Supported || len(catalog.Categories) != 3 || len(catalog.Goods) != 2 || len(catalog.Channels) != 2 {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}
	if catalog.Channels[0].Brand != "alipay" || catalog.Channels[1].Brand != "wechat" {
		t.Fatalf("unexpected channel brands: %+v", catalog.Channels)
	}
	if _, err := svc.RedeemShopCatalog(context.Background(), false); err != nil || catHits.Load() != 1 {
		t.Fatalf("expected cache hit, hits=%d err=%v", catHits.Load(), err)
	}
	if _, err := svc.RedeemShopCatalog(context.Background(), true); err != nil || catHits.Load() != 2 {
		t.Fatalf("expected force refresh, hits=%d err=%v", catHits.Load(), err)
	}

	// 2. Create in-app payment order -> returns payUrl + extracted QR code
	order, err := svc.CreateRedeemShopOrder(context.Background(), buyer, CreateRedeemShopOrderRequest{
		GoodsKey:  "97lyob",
		Quantity:  1,
		ChannelID: 4,
	}, "127.0.0.1")
	if err != nil {
		t.Fatalf("CreateRedeemShopOrder: %v", err)
	}
	if order.TradeNo != "WZ202612180001" || order.Status != "pending" || order.QRCode != "weixin://wxpay/bizpayurl?pr=mockqr123" {
		t.Fatalf("unexpected order: %+v", order)
	}

	// Cross-user isolation check
	if _, err := svc.QueryRedeemShopOrder(context.Background(), other, order.TradeNo, "127.0.0.1"); err == nil {
		t.Fatal("expected other user querying buyer's tradeNo to be rejected")
	}

	// 3. Poll while unpaid -> stays pending
	pendingView, err := svc.QueryRedeemShopOrder(context.Background(), buyer, order.TradeNo, "127.0.0.1")
	if err != nil || pendingView.Status != "pending" {
		t.Fatalf("expected pending before payment: %+v, %v", pendingView, err)
	}

	// 4. Mark paid -> polls, fetches Order/info cards, auto-redeems local 32-char code, preserves non-local card!
	paid.Store(true)
	paidView, err := svc.QueryRedeemShopOrder(context.Background(), buyer, order.TradeNo, "127.0.0.1")
	if err != nil {
		t.Fatalf("QueryRedeemShopOrder(paid): %v", err)
	}
	if paidView.Status != "paid" || paidView.RedeemedCount != 1 || len(paidView.Cards) != 2 {
		t.Fatalf("unexpected paid view: %+v", paidView)
	}
	if !paidView.Cards[0].Redeemed || paidView.Cards[0].Code != deliveredCode || paidView.Account == nil || paidView.Account.AvailableMicrocredits != 10*CreditScale {
		t.Fatalf("auto-redeem did not credit buyer: %+v", paidView)
	}
	if paidView.Cards[1].Redeemed || paidView.Cards[1].Raw != "EXT-NON-LOCAL-CARD-001" {
		t.Fatalf("non-local card not preserved cleanly: %+v", paidView.Cards[1])
	}

	// 5. Idempotent second poll returns exact cached settled view without double-redeem error
	again, err := svc.QueryRedeemShopOrder(context.Background(), buyer, order.TradeNo, "127.0.0.1")
	if err != nil || again.Status != "paid" || again.RedeemedCount != 1 {
		t.Fatalf("idempotent re-poll failed: %+v, %v", again, err)
	}
}
