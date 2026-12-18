package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	redeemShopCacheTTL         = 45 * time.Second
	redeemShopMaxResponseBytes = 2 << 20
	redeemShopUserAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	wzypTokenPattern    = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
	htmlTagStripPattern = regexp.MustCompile(`<[^>]+>`)
)

type RedeemShopCategory struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	GoodsCount int    `json:"goodsCount"`
}

type RedeemShopGood struct {
	Key          string  `json:"key"`
	Name         string  `json:"name"`
	Price        float64 `json:"price"`
	MarketPrice  float64 `json:"marketPrice,omitempty"`
	Description  string  `json:"description,omitempty"`
	CategoryID   int64   `json:"categoryId"`
	CategoryName string  `json:"categoryName,omitempty"`
	StockCount   int     `json:"stockCount"`
	StockLabel   string  `json:"stockLabel"`
	InStock      bool    `json:"inStock"`
	Link         string  `json:"link"`
}

type RedeemShopCatalog struct {
	Supported  bool                 `json:"supported"`
	Provider   string               `json:"provider,omitempty"`
	ShopURL    string               `json:"shopUrl"`
	ShopName   string               `json:"shopName,omitempty"`
	TotalGoods int                  `json:"totalGoods"`
	Categories []RedeemShopCategory `json:"categories"`
	Goods      []RedeemShopGood     `json:"goods"`
	FetchedAt  *time.Time           `json:"fetchedAt,omitempty"`
}

type redeemShopCacheEntry struct {
	catalog   RedeemShopCatalog
	fetchedAt time.Time
}

type parsedWzypShop struct {
	Origin      string
	Host        string
	Token       string
	CategoryKey string
}

func parseWzypShopURL(rawURL string, allowInsecureLocal bool) (*parsedWzypShop, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return nil, nil
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(allowInsecureLocal && scheme == "http") {
		return nil, nil
	}
	hostname := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if hostname == "" {
		return nil, nil
	}
	if !allowInsecureLocal && isBlockedRedeemShopHost(hostname) {
		return nil, BadAuthRequest("兑换码购买链接指向受限地址")
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(segments) < 2 || len(segments) > 3 || strings.ToLower(segments[0]) != "shop" {
		return nil, nil
	}
	token := strings.TrimSpace(segments[1])
	if !wzypTokenPattern.MatchString(token) {
		return nil, nil
	}
	categoryKey := ""
	if len(segments) == 3 {
		categoryKey = strings.TrimSpace(segments[2])
		if categoryKey != "" && !wzypTokenPattern.MatchString(categoryKey) {
			return nil, nil
		}
	}
	return &parsedWzypShop{
		Origin:      fmt.Sprintf("%s://%s", scheme, parsed.Host),
		Host:        parsed.Host,
		Token:       token,
		CategoryKey: categoryKey,
	}, nil
}

func isBlockedRedeemShopHost(hostname string) bool {
	if hostname == "localhost" || strings.HasSuffix(hostname, ".localhost") || strings.HasSuffix(hostname, ".local") || strings.HasSuffix(hostname, ".internal") {
		return true
	}
	if ip := net.ParseIP(hostname); ip != nil {
		return isPrivateOrLocalIP(ip)
	}
	return false
}

func isPrivateOrLocalIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified()
}

func newSafeRedeemShopHTTPClient() *http.Client {
	dialer := &net.Dialer{Timeout: 6 * time.Second, KeepAlive: 30 * time.Second}
	transport := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil {
				return nil, err
			}
			if len(ips) == 0 {
				return nil, errors.New("无法解析发卡店铺地址")
			}
			for _, ip := range ips {
				if isPrivateOrLocalIP(ip.IP) {
					return nil, errors.New("拒绝访问内网或回环地址")
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
		TLSHandshakeTimeout:   6 * time.Second,
		ResponseHeaderTimeout: 8 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       30 * time.Second,
	}
	return &http.Client{
		Timeout:   12 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errors.New("重定向次数过多")
			}
			if strings.ToLower(req.URL.Scheme) != "https" || isBlockedRedeemShopHost(strings.ToLower(req.URL.Hostname())) {
				return errors.New("拒绝重定向至不安全地址")
			}
			return nil
		},
	}
}

type flexFloat float64

func (f *flexFloat) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(trimmed, "\"") && strings.HasSuffix(trimmed, "\"") {
		unquoted, err := strconv.Unquote(trimmed)
		if err != nil {
			return err
		}
		trimmed = strings.TrimSpace(unquoted)
		if trimmed == "" {
			*f = 0
			return nil
		}
	}
	val, err := strconv.ParseFloat(trimmed, 64)
	if err != nil {
		return err
	}
	*f = flexFloat(val)
	return nil
}

type wzypShopInfoResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Nickname string `json:"nickname"`
	} `json:"data"`
}

type wzypCategoryListResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data []struct {
		ID         int64  `json:"id"`
		Name       string `json:"name"`
		GoodsCount int    `json:"goods_count"`
	} `json:"data"`
}

type wzypGoodsListResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Total int `json:"total"`
		List  []struct {
			Link        string    `json:"link"`
			GoodsKey    string    `json:"goods_key"`
			Name        string    `json:"name"`
			Price       flexFloat `json:"price"`
			MarketPrice flexFloat `json:"market_price"`
			Description string    `json:"description"`
			Category    *struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"category"`
			Extend *struct {
				StockCount    int `json:"stock_count"`
				ShowStockType int `json:"show_stock_type"`
			} `json:"extend"`
		} `json:"list"`
	} `json:"data"`
}

func (s *Service) RedeemShopCatalog(ctx context.Context, forceRefresh bool) (*RedeemShopCatalog, error) {
	appearance, err := s.Appearance()
	if err != nil {
		return nil, err
	}
	shopURL := strings.TrimSpace(appearance.RedeemPurchaseURL)
	if shopURL == "" {
		return &RedeemShopCatalog{
			Supported:  false,
			ShopURL:    "",
			Categories: []RedeemShopCategory{},
			Goods:      []RedeemShopGood{},
		}, nil
	}

	allowInsecureLocal := s.redeemShopClient != nil
	parsed, err := parseWzypShopURL(shopURL, allowInsecureLocal)
	if err != nil {
		return nil, err
	}
	if parsed == nil {
		return &RedeemShopCatalog{
			Supported:  false,
			ShopURL:    shopURL,
			Categories: []RedeemShopCategory{},
			Goods:      []RedeemShopGood{},
		}, nil
	}

	if !forceRefresh {
		s.redeemShopMu.Lock()
		if entry, ok := s.redeemShopCache[shopURL]; ok && time.Since(entry.fetchedAt) < redeemShopCacheTTL {
			copyCatalog := entry.catalog
			s.redeemShopMu.Unlock()
			return &copyCatalog, nil
		}
		s.redeemShopMu.Unlock()
	}

	client := s.redeemShopClient
	if client == nil {
		client = newSafeRedeemShopHTTPClient()
	}
	catalog, err := fetchWzypShopCatalog(ctx, client, parsed, shopURL)
	if err != nil {
		// 远端短暂抖动时降级返回旧缓存，避免页面空白。
		s.redeemShopMu.Lock()
		if entry, ok := s.redeemShopCache[shopURL]; ok && time.Since(entry.fetchedAt) < 10*time.Minute {
			copyCatalog := entry.catalog
			s.redeemShopMu.Unlock()
			return &copyCatalog, nil
		}
		s.redeemShopMu.Unlock()
		return nil, BadAuthRequest("读取发卡店铺商品失败，请稍后刷新或点击新窗口打开购买")
	}

	s.redeemShopMu.Lock()
	if s.redeemShopCache == nil {
		s.redeemShopCache = make(map[string]redeemShopCacheEntry, 4)
	}
	s.redeemShopCache[shopURL] = redeemShopCacheEntry{catalog: *catalog, fetchedAt: time.Now()}
	s.redeemShopMu.Unlock()
	return catalog, nil
}

func postWzypJSON(ctx context.Context, client *http.Client, origin string, referer string, path string, payload map[string]any, out any) error {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(encoded))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", redeemShopUserAgent)
	req.Header.Set("Origin", origin)
	req.Header.Set("Referer", referer)

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("upstream status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, redeemShopMaxResponseBytes))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, out)
}

func fetchWzypShopCatalog(ctx context.Context, client *http.Client, parsed *parsedWzypShop, shopURL string) (*RedeemShopCatalog, error) {
	basePayload := map[string]any{
		"token":      parsed.Token,
		"goods_type": "card",
	}
	if parsed.CategoryKey != "" {
		basePayload["category_key"] = parsed.CategoryKey
	}

	var catResp wzypCategoryListResp
	if err := postWzypJSON(ctx, client, parsed.Origin, shopURL, "/shopApi/Shop/categoryList", basePayload, &catResp); err != nil {
		return nil, err
	}
	if catResp.Code != 1 {
		return nil, fmt.Errorf("category list code %d: %s", catResp.Code, catResp.Msg)
	}

	goodsPayload := map[string]any{
		"token":       parsed.Token,
		"goods_type":  "card",
		"category_id": 0,
		"page":        1,
		"limit":       100,
	}
	if parsed.CategoryKey != "" {
		goodsPayload["category_key"] = parsed.CategoryKey
	}
	var goodsResp wzypGoodsListResp
	if err := postWzypJSON(ctx, client, parsed.Origin, shopURL, "/shopApi/Shop/goodsList", goodsPayload, &goodsResp); err != nil {
		return nil, err
	}
	if goodsResp.Code != 1 {
		return nil, fmt.Errorf("goods list code %d: %s", goodsResp.Code, goodsResp.Msg)
	}

	shopName := ""
	var infoResp wzypShopInfoResp
	infoPayload := map[string]any{"token": parsed.Token}
	if parsed.CategoryKey != "" {
		infoPayload["category_key"] = parsed.CategoryKey
	}
	if err := postWzypJSON(ctx, client, parsed.Origin, shopURL, "/shopApi/Shop/info", infoPayload, &infoResp); err == nil && infoResp.Code == 1 {
		shopName = strings.TrimSpace(infoResp.Data.Nickname)
	}

	categories := make([]RedeemShopCategory, 0, len(catResp.Data))
	for _, item := range catResp.Data {
		name := strings.TrimSpace(item.Name)
		if name == "" {
			continue
		}
		categories = append(categories, RedeemShopCategory{
			ID:         item.ID,
			Name:       name,
			GoodsCount: item.GoodsCount,
		})
	}

	goods := make([]RedeemShopGood, 0, len(goodsResp.Data.List))
	for _, item := range goodsResp.Data.List {
		key := strings.TrimSpace(item.GoodsKey)
		name := strings.TrimSpace(item.Name)
		if key == "" || name == "" || !wzypTokenPattern.MatchString(key) {
			continue
		}
		catID := int64(0)
		catName := ""
		if item.Category != nil {
			catID = item.Category.ID
			catName = strings.TrimSpace(item.Category.Name)
		}
		stockCount := 0
		showStockType := 0
		if item.Extend != nil {
			stockCount = item.Extend.StockCount
			showStockType = item.Extend.ShowStockType
		}
		stockLabel := formatRedeemShopStockLabel(stockCount, showStockType)
		plainDesc := cleanRedeemShopDescription(item.Description)
		goods = append(goods, RedeemShopGood{
			Key:          key,
			Name:         name,
			Price:        float64(item.Price),
			MarketPrice:  float64(item.MarketPrice),
			Description:  plainDesc,
			CategoryID:   catID,
			CategoryName: catName,
			StockCount:   stockCount,
			StockLabel:   stockLabel,
			InStock:      stockCount > 0,
			Link:         parsed.Origin + "/item/" + key,
		})
	}

	now := time.Now().UTC()
	total := goodsResp.Data.Total
	if total < len(goods) {
		total = len(goods)
	}
	return &RedeemShopCatalog{
		Supported:  true,
		Provider:   "wzyp",
		ShopURL:    shopURL,
		ShopName:   shopName,
		TotalGoods: total,
		Categories: categories,
		Goods:      goods,
		FetchedAt:  &now,
	}, nil
}

func formatRedeemShopStockLabel(stockCount int, showStockType int) string {
	if stockCount <= 0 {
		return "暂时缺货"
	}
	if showStockType == 1 {
		return fmt.Sprintf("库存 %d", stockCount)
	}
	if stockCount <= 5 {
		return fmt.Sprintf("仅剩 %d 件", stockCount)
	}
	return "库存充足"
}

func cleanRedeemShopDescription(raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}
	stripped := htmlTagStripPattern.ReplaceAllString(raw, " ")
	stripped = strings.Join(strings.Fields(stripped), " ")
	return truncateRunes(stripped, 120)
}
