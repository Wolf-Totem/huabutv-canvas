package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"huabutv/backend/internal/database"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"
)

func TestRedeemShopCatalogFetchesCachesAndRefreshesWzyp(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/shopApi/Shop/info":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 1, "msg": "success",
				"data": map[string]any{"nickname": "兑换码购买"},
			})
		case "/shopApi/Shop/categoryList":
			hits.Add(1)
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
							"description": "<p>秒发 <b>32位</b> 卡密</p>",
							"category":    map[string]any{"id": 226089, "name": "10元"},
							"extend":      map[string]any{"stock_count": 179, "show_stock_type": 0},
						},
						{
							"goods_key": "h4g5h5", "name": "100 会员月卡", "price": 100, "market_price": 120,
							"description": "",
							"category":    map[string]any{"id": 226077, "name": "100元"},
							"extend":      map[string]any{"stock_count": 0, "show_stock_type": 0},
						},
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
	svc := New(repository.New(db), t.TempDir())
	svc.redeemShopClient = srv.Client()

	rawAppearance, _ := json.Marshal(map[string]any{"redeemPurchaseUrl": srv.URL + "/shop/9FSLSKTX"})
	if err := db.Create(&model.SystemSetting{Key: "appearance", ValueJSON: string(rawAppearance)}).Error; err != nil {
		t.Fatal(err)
	}
	// PublicAppearance only permits https:// URLs, so verify parseWzypShopURL directly for https + SSRF,
	// and verify fetchWzypShopCatalog directly against our local httptest server.
	parsed, err := parseWzypShopURL("https://wzyp.cn/shop/9FSLSKTX", false)
	if err != nil || parsed == nil || parsed.Token != "9FSLSKTX" || parsed.Origin != "https://wzyp.cn" {
		t.Fatalf("parseWzypShopURL(wzyp) = %+v, %v", parsed, err)
	}
	if _, err := parseWzypShopURL("https://127.0.0.1/shop/9FSLSKTX", false); err == nil {
		t.Fatal("expected loopback shop URL to be rejected")
	}
	if nonShop, err := parseWzypShopURL("https://example.com/custom-store", false); err != nil || nonShop != nil {
		t.Fatalf("expected non-shop URL to return nil without error, got %+v, %v", nonShop, err)
	}

	catalog, err := svc.RedeemShopCatalog(context.Background(), false)
	if err != nil {
		t.Fatalf("RedeemShopCatalog(1): %v", err)
	}
	if !catalog.Supported || catalog.ShopName != "兑换码购买" || len(catalog.Categories) != 3 || len(catalog.Goods) != 2 {
		t.Fatalf("unexpected catalog: %+v", catalog)
	}
	if catalog.Goods[0].Price != 10 || catalog.Goods[0].StockLabel != "库存充足" || !catalog.Goods[0].InStock || catalog.Goods[0].Description != "秒发 32位 卡密" {
		t.Fatalf("unexpected first good: %+v", catalog.Goods[0])
	}
	if catalog.Goods[1].InStock || catalog.Goods[1].StockLabel != "暂时缺货" || catalog.Goods[1].Link != srv.URL+"/item/h4g5h5" {
		t.Fatalf("unexpected second good: %+v", catalog.Goods[1])
	}
	// Second call without refresh hits cache
	if _, err := svc.RedeemShopCatalog(context.Background(), false); err != nil {
		t.Fatalf("RedeemShopCatalog(cached): %v", err)
	}
	if hits.Load() != 1 {
		t.Fatalf("hits after cache = %d, want 1", hits.Load())
	}
	// Force refresh bypasses cache
	if _, err := svc.RedeemShopCatalog(context.Background(), true); err != nil {
		t.Fatalf("RedeemShopCatalog(refresh): %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits after refresh = %d, want 2", hits.Load())
	}
}
