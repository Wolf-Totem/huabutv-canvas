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
	"sync"
	"time"

	"huabutv/backend/internal/model"
)

const (
	redeemShopCacheTTL         = 45 * time.Second
	redeemShopOrderTTL         = 2 * time.Hour
	redeemShopMaxOrders        = 2000
	redeemShopMaxResponseBytes = 2 << 20
	redeemShopQRProbeMaxBytes  = 256 << 10
	redeemShopUserAgent        = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var (
	wzypTokenPattern     = regexp.MustCompile(`^[A-Za-z0-9_-]{2,64}$`)
	wzypTradeNoPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{4,80}$`)
	htmlTagStripPattern  = regexp.MustCompile(`<[^>]+>`)
	redeemHex32WordRegex = regexp.MustCompile(`(?i)\b([a-f0-9]{32})\b`)
	redeemHex32AnyRegex  = regexp.MustCompile(`(?i)([a-f0-9]{32})`)
	nonHexStripRegex     = regexp.MustCompile(`(?i)[^a-f0-9]+`)
	paymentQRURIRegex    = regexp.MustCompile(`(weixin://wxpay/[^\s"'<>\\]+|https://qr\.alipay\.com/[^\s"'<>\\]+)`)
)

type RedeemShopCategory struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	GoodsCount int    `json:"goodsCount"`
}

type RedeemShopChannel struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Code        string `json:"code"`
	PayTypeName string `json:"payTypeName,omitempty"`
	Brand       string `json:"brand"`
}

type RedeemShopGood struct {
	Key                 string  `json:"key"`
	Name                string  `json:"name"`
	Price               float64 `json:"price"`
	MarketPrice         float64 `json:"marketPrice,omitempty"`
	Description         string  `json:"description,omitempty"`
	CategoryID          int64   `json:"categoryId"`
	CategoryName        string  `json:"categoryName,omitempty"`
	StockCount          int     `json:"stockCount"`
	StockLabel          string  `json:"stockLabel"`
	InStock             bool    `json:"inStock"`
	LimitCount          int     `json:"limitCount"`
	ContactFormat       string  `json:"contactFormat,omitempty"`
	QueryPasswordStatus int     `json:"queryPasswordStatus,omitempty"`
	Link                string  `json:"link"`
}

type RedeemShopCatalog struct {
	Supported  bool                 `json:"supported"`
	Provider   string               `json:"provider,omitempty"`
	ShopURL    string               `json:"shopUrl"`
	ShopName   string               `json:"shopName,omitempty"`
	TotalGoods int                  `json:"totalGoods"`
	Categories []RedeemShopCategory `json:"categories"`
	Channels   []RedeemShopChannel  `json:"channels"`
	Goods      []RedeemShopGood     `json:"goods"`
	FetchedAt  *time.Time           `json:"fetchedAt,omitempty"`
}

type CreateRedeemShopOrderRequest struct {
	GoodsKey      string `json:"goodsKey"`
	Quantity      int    `json:"quantity"`
	ChannelID     int64  `json:"channelId"`
	Contact       string `json:"contact"`
	QueryPassword string `json:"queryPassword"`
}

type RedeemShopDeliveredCard struct {
	Raw      string               `json:"raw"`
	Code     string               `json:"code,omitempty"`
	Redeemed bool                 `json:"redeemed"`
	Message  string               `json:"message,omitempty"`
	Reward   *RedeemRewardSummary `json:"reward,omitempty"`
}

type RedeemShopOrderView struct {
	TradeNo       string                    `json:"tradeNo"`
	Status        string                    `json:"status"` // "pending" | "paid"
	GoodsKey      string                    `json:"goodsKey"`
	GoodsName     string                    `json:"goodsName"`
	Quantity      int                       `json:"quantity"`
	TotalAmount   float64                   `json:"totalAmount"`
	ChannelID     int64                     `json:"channelId"`
	ChannelName   string                    `json:"channelName,omitempty"`
	ChannelBrand  string                    `json:"channelBrand,omitempty"`
	PayURL        string                    `json:"payUrl,omitempty"`
	QRCode        string                    `json:"qrCode,omitempty"`
	Cards         []RedeemShopDeliveredCard `json:"cards,omitempty"`
	RedeemedCount int                       `json:"redeemedCount"`
	Account       *model.CreditAccount      `json:"account,omitempty"`
	CreatedAt     time.Time                 `json:"createdAt"`
	PaidAt        *time.Time                `json:"paidAt,omitempty"`
}

type redeemShopOrderSession struct {
	mu            sync.Mutex
	TradeNo       string
	UserID        string
	Origin        string
	ShopURL       string
	GoodsKey      string
	GoodsName     string
	Quantity      int
	TotalAmount   float64
	ChannelID     int64
	ChannelName   string
	ChannelBrand  string
	PayURL        string
	QRCode        string
	QueryPassword string
	CreatedAt     time.Time
	Settled       bool
	PaidAt        *time.Time
	Cards         []RedeemShopDeliveredCard
	RedeemedCount int
	Account       *model.CreditAccount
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

type wzypChannelListResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data []struct {
		ID       int64  `json:"id"`
		Name     string `json:"name"`
		ShowName string `json:"show_name"`
		Code     string `json:"code"`
		Status   int    `json:"status"`
		PayType  *struct {
			Name string `json:"name"`
		} `json:"paytype"`
	} `json:"data"`
}

type wzypGoodsListResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		Total int `json:"total"`
		List  []struct {
			Link          string    `json:"link"`
			GoodsKey      string    `json:"goods_key"`
			Name          string    `json:"name"`
			Price         flexFloat `json:"price"`
			MarketPrice   flexFloat `json:"market_price"`
			Description   string    `json:"description"`
			ContactFormat string    `json:"contact_format"`
			Category      *struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"category"`
			Extend *struct {
				StockCount          int `json:"stock_count"`
				ShowStockType       int `json:"show_stock_type"`
				LimitCount          int `json:"limit_count"`
				QueryPasswordStatus int `json:"query_password_status"`
			} `json:"extend"`
		} `json:"list"`
	} `json:"data"`
}

type wzypPayOrderResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		TradeNo     string    `json:"trade_no"`
		TotalAmount flexFloat `json:"total_amount"`
		PayURL      string    `json:"payurl"`
	} `json:"data"`
}

type wzypPayQueryResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
}

type wzypOrderInfoResp struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data struct {
		TradeNo  string `json:"trade_no"`
		Status   int    `json:"status"`
		Response *struct {
			Cards []string `json:"cards"`
		} `json:"response"`
	} `json:"data"`
}

func (s *Service) redeemShopHTTPClient() *http.Client {
	if s.redeemShopClient != nil {
		return s.redeemShopClient
	}
	return newSafeRedeemShopHTTPClient()
}

func (s *Service) RedeemShopCatalog(ctx context.Context, forceRefresh bool) (*RedeemShopCatalog, error) {
	if err := s.RequireFeature(FeatureRedeemShop); err != nil {
		return nil, err
	}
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
			Channels:   []RedeemShopChannel{},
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
			Channels:   []RedeemShopChannel{},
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

	catalog, err := fetchWzypShopCatalog(ctx, s.redeemShopHTTPClient(), parsed, shopURL)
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

func (s *Service) CreateRedeemShopOrder(ctx context.Context, user *model.User, req CreateRedeemShopOrderRequest, clientIP string) (*RedeemShopOrderView, error) {
	if user == nil {
		return nil, Unauthorized("请先登录")
	}
	if err := s.RequireFeature(FeatureRedeemShop); err != nil {
		return nil, err
	}
	goodsKey := strings.TrimSpace(req.GoodsKey)
	if !wzypTokenPattern.MatchString(goodsKey) {
		return nil, BadAuthRequest("商品标识无效，请刷新商品后重试")
	}
	qty := req.Quantity
	if qty <= 0 {
		qty = 1
	}
	if qty > 50 {
		return nil, BadAuthRequest("单笔最多购买 50 件")
	}
	if req.ChannelID <= 0 {
		return nil, BadAuthRequest("请选择支付方式")
	}

	catalog, err := s.RedeemShopCatalog(ctx, false)
	if err != nil {
		return nil, err
	}
	if !catalog.Supported {
		return nil, BadAuthRequest("当前发卡店铺不支持站内直付，请使用新窗口打开购买")
	}
	allowInsecureLocal := s.redeemShopClient != nil
	parsed, err := parseWzypShopURL(catalog.ShopURL, allowInsecureLocal)
	if err != nil || parsed == nil {
		return nil, BadAuthRequest("发卡店铺地址配置无效")
	}

	var selectedGood *RedeemShopGood
	for i := range catalog.Goods {
		if catalog.Goods[i].Key == goodsKey {
			selectedGood = &catalog.Goods[i]
			break
		}
	}
	if selectedGood == nil {
		return nil, BadAuthRequest("所选商品已下架或变更，请点击刷新库存")
	}
	if !selectedGood.InStock {
		return nil, BadAuthRequest("该商品暂时缺货，请选择其他套餐")
	}
	if selectedGood.LimitCount > 1 && qty < selectedGood.LimitCount {
		return nil, BadAuthRequest(fmt.Sprintf("该商品最少 %d 件起购", selectedGood.LimitCount))
	}
	if selectedGood.StockCount > 0 && qty > selectedGood.StockCount {
		return nil, BadAuthRequest(fmt.Sprintf("当前库存仅剩 %d 件", selectedGood.StockCount))
	}

	var selectedChannel *RedeemShopChannel
	for i := range catalog.Channels {
		if catalog.Channels[i].ID == req.ChannelID {
			selectedChannel = &catalog.Channels[i]
			break
		}
	}
	if selectedChannel == nil {
		return nil, BadAuthRequest("所选支付渠道已停用，请刷新重试")
	}

	contact := strings.TrimSpace(req.Contact)
	if contact == "" {
		contact = defaultRedeemShopContact(user, selectedGood.ContactFormat)
	}
	if contact == "" {
		return nil, BadAuthRequest("请填写用于查单的联系方式（邮箱/手机号或账号）")
	}
	queryPassword := truncateRunes(strings.TrimSpace(req.QueryPassword), 32)
	if selectedGood.QueryPasswordStatus == 1 && queryPassword == "" {
		queryPassword = truncateRunes(strings.ReplaceAll(newID(), "-", ""), 12)
	}

	payload := map[string]any{
		"goods_key":   goodsKey,
		"quantity":    qty,
		"coupon_code": "",
		"channel_id":  req.ChannelID,
		"contact":     truncateRunes(contact, 80),
		"extend":      map[string]any{},
	}
	if queryPassword != "" {
		payload["query_password"] = queryPassword
	}

	client := s.redeemShopHTTPClient()
	var orderResp wzypPayOrderResp
	if err := postWzypJSON(ctx, client, parsed.Origin, selectedGood.Link, "/shopApi/Pay/order", payload, &orderResp); err != nil {
		return nil, BadAuthRequest("创建发卡支付订单失败，请稍后重试或新窗口购买")
	}
	if orderResp.Code != 1 || strings.TrimSpace(orderResp.Data.TradeNo) == "" {
		msg := strings.TrimSpace(orderResp.Msg)
		if msg == "" {
			msg = "创建发卡支付订单失败"
		}
		return nil, BadAuthRequest(msg)
	}
	tradeNo := strings.TrimSpace(orderResp.Data.TradeNo)
	if !wzypTradeNoPattern.MatchString(tradeNo) {
		return nil, BadAuthRequest("上游返回的订单号格式异常")
	}
	payURL := sanitizeExternalPayURL(orderResp.Data.PayURL, allowInsecureLocal)
	totalAmount := float64(orderResp.Data.TotalAmount)
	if totalAmount <= 0 {
		totalAmount = selectedGood.Price * float64(qty)
	}

	qrCode := ""
	if payURL != "" && strings.HasPrefix(payURL, parsed.Origin+"/") {
		qrCode = probeSameOriginQRCode(ctx, client, payURL, selectedGood.Link)
	}

	session := &redeemShopOrderSession{
		TradeNo:       tradeNo,
		UserID:        user.ID,
		Origin:        parsed.Origin,
		ShopURL:       catalog.ShopURL,
		GoodsKey:      selectedGood.Key,
		GoodsName:     selectedGood.Name,
		Quantity:      qty,
		TotalAmount:   totalAmount,
		ChannelID:     selectedChannel.ID,
		ChannelName:   selectedChannel.Name,
		ChannelBrand:  selectedChannel.Brand,
		PayURL:        payURL,
		QRCode:        qrCode,
		QueryPassword: queryPassword,
		CreatedAt:     time.Now().UTC(),
	}

	s.redeemShopMu.Lock()
	if s.redeemShopOrders == nil {
		s.redeemShopOrders = make(map[string]*redeemShopOrderSession, 32)
	}
	pruneExpiredRedeemShopOrdersLocked(s.redeemShopOrders)
	s.redeemShopOrders[tradeNo] = session
	s.redeemShopMu.Unlock()

	// 0 元免费卡直接查询并发放
	if float64(orderResp.Data.TotalAmount) == 0 && payURL == "" {
		return s.QueryRedeemShopOrder(ctx, user, tradeNo, clientIP)
	}
	return session.snapshot(), nil
}

func (s *Service) QueryRedeemShopOrder(ctx context.Context, user *model.User, tradeNo string, clientIP string) (*RedeemShopOrderView, error) {
	if user == nil {
		return nil, Unauthorized("请先登录")
	}
	tradeNo = strings.TrimSpace(tradeNo)
	if !wzypTradeNoPattern.MatchString(tradeNo) {
		return nil, BadAuthRequest("订单号无效")
	}

	s.redeemShopMu.Lock()
	session := s.redeemShopOrders[tradeNo]
	s.redeemShopMu.Unlock()
	if session == nil || session.UserID != user.ID {
		return nil, NotFound("未找到该支付订单，请重新下单或前往店铺查询")
	}

	session.mu.Lock()
	defer session.mu.Unlock()
	if session.Settled {
		return session.snapshot(), nil
	}

	client := s.redeemShopHTTPClient()
	var queryResp wzypPayQueryResp
	if err := postWzypJSON(ctx, client, session.Origin, session.ShopURL, "/shopApi/Pay/query", map[string]any{"trade_no": tradeNo}, &queryResp); err != nil {
		return session.snapshot(), nil
	}
	if queryResp.Code != 1 {
		return session.snapshot(), nil
	}

	infoPayload := map[string]any{
		"trade_no": tradeNo,
		"dump":     1,
	}
	if session.QueryPassword != "" {
		infoPayload["query_password"] = session.QueryPassword
	}
	var infoResp wzypOrderInfoResp
	if err := postWzypJSON(ctx, client, session.Origin, session.ShopURL, "/shopApi/Order/info", infoPayload, &infoResp); err != nil {
		return nil, BadAuthRequest("已检测到支付成功，正在等待发卡平台出卡，请 2 秒后重试")
	}
	if infoResp.Code != 1 || infoResp.Data.Status != 1 {
		return session.snapshot(), nil
	}

	rawCards := []string{}
	if infoResp.Data.Response != nil {
		rawCards = infoResp.Data.Response.Cards
	}
	delivered := make([]RedeemShopDeliveredCard, 0, len(rawCards))
	redeemedCount := 0
	var latestAccount *model.CreditAccount

	for _, rawCard := range rawCards {
		trimmed := strings.TrimSpace(rawCard)
		if trimmed == "" {
			continue
		}
		extracted := extractRedeemCodeHex(trimmed)
		if extracted == "" {
			delivered = append(delivered, RedeemShopDeliveredCard{
				Raw:      trimmed,
				Redeemed: false,
				Message:  "非本站 32 位兑换码格式，已保留原卡密供您复制",
			})
			continue
		}
		res, redeemErr := s.RedeemCode(user, extracted, clientIP)
		if redeemErr != nil {
			delivered = append(delivered, RedeemShopDeliveredCard{
				Raw:      trimmed,
				Code:     extracted,
				Redeemed: false,
				Message:  redeemErr.Error(),
			})
			continue
		}
		redeemedCount++
		rewardCopy := res.Reward
		latestAccount = res.Account
		delivered = append(delivered, RedeemShopDeliveredCard{
			Raw:      trimmed,
			Code:     extracted,
			Redeemed: true,
			Reward:   &rewardCopy,
		})
	}

	now := time.Now().UTC()
	session.Settled = true
	session.PaidAt = &now
	session.Cards = delivered
	session.RedeemedCount = redeemedCount
	session.Account = latestAccount
	return session.snapshot(), nil
}

func (s *redeemShopOrderSession) snapshot() *RedeemShopOrderView {
	status := "pending"
	if s.Settled {
		status = "paid"
	}
	cards := make([]RedeemShopDeliveredCard, len(s.Cards))
	copy(cards, s.Cards)
	return &RedeemShopOrderView{
		TradeNo:       s.TradeNo,
		Status:        status,
		GoodsKey:      s.GoodsKey,
		GoodsName:     s.GoodsName,
		Quantity:      s.Quantity,
		TotalAmount:   s.TotalAmount,
		ChannelID:     s.ChannelID,
		ChannelName:   s.ChannelName,
		ChannelBrand:  s.ChannelBrand,
		PayURL:        s.PayURL,
		QRCode:        s.QRCode,
		Cards:         cards,
		RedeemedCount: s.RedeemedCount,
		Account:       s.Account,
		CreatedAt:     s.CreatedAt,
		PaidAt:        s.PaidAt,
	}
}

func pruneExpiredRedeemShopOrdersLocked(orders map[string]*redeemShopOrderSession) {
	cutoff := time.Now().UTC().Add(-redeemShopOrderTTL)
	for key, item := range orders {
		if item.CreatedAt.Before(cutoff) {
			delete(orders, key)
		}
	}
	for len(orders) >= redeemShopMaxOrders {
		var oldestKey string
		var oldestTime time.Time
		for key, item := range orders {
			if oldestKey == "" || item.CreatedAt.Before(oldestTime) {
				oldestKey = key
				oldestTime = item.CreatedAt
			}
		}
		if oldestKey == "" {
			break
		}
		delete(orders, oldestKey)
	}
}

func defaultRedeemShopContact(user *model.User, contactFormat string) string {
	switch strings.ToLower(strings.TrimSpace(contactFormat)) {
	case "email":
		return strings.TrimSpace(user.Email)
	case "mobile", "phone":
		return strings.TrimSpace(user.Phone)
	default:
		if email := strings.TrimSpace(user.Email); email != "" {
			return email
		}
		if phone := strings.TrimSpace(user.Phone); phone != "" {
			return phone
		}
		return strings.TrimSpace(user.Username)
	}
}

func sanitizeExternalPayURL(raw string, allowInsecureLocal bool) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	scheme := strings.ToLower(parsed.Scheme)
	if scheme != "https" && !(allowInsecureLocal && scheme == "http") {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	if host == "" || (!allowInsecureLocal && isBlockedRedeemShopHost(host)) {
		return ""
	}
	return parsed.String()
}

func probeSameOriginQRCode(ctx context.Context, client *http.Client, payURL string, referer string) string {
	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, payURL, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("User-Agent", redeemShopUserAgent)
	req.Header.Set("Referer", referer)
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ""
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, redeemShopQRProbeMaxBytes))
	if err != nil {
		return ""
	}
	match := paymentQRURIRegex.FindStringSubmatch(string(body))
	if len(match) >= 2 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

func extractRedeemCodeHex(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if m := redeemHex32WordRegex.FindStringSubmatch(trimmed); len(m) >= 2 {
		return strings.ToLower(m[1])
	}
	compact := strings.ToLower(nonHexStripRegex.ReplaceAllString(trimmed, ""))
	if len(compact) == 32 {
		return compact
	}
	if m := redeemHex32AnyRegex.FindStringSubmatch(trimmed); len(m) >= 2 {
		return strings.ToLower(m[1])
	}
	return ""
}

func detectChannelBrand(code string, name string) string {
	combined := strings.ToLower(strings.TrimSpace(code + " " + name))
	switch {
	case strings.Contains(combined, "alipay") || strings.Contains(combined, "支付宝"):
		return "alipay"
	case strings.Contains(combined, "weixin") || strings.Contains(combined, "wechat") || strings.Contains(combined, "微信"):
		return "wechat"
	case strings.Contains(combined, "qq"):
		return "qq"
	case strings.Contains(combined, "usdt"):
		return "usdt"
	default:
		return "other"
	}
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

	// 动态翻页拉取全部卡密商品（最多 3 页 × 100 = 300 款），确保发卡站后台新增商品自动全量同步。
	const pageLimit = 100
	var allRawGoods []RedeemShopGood
	totalGoods := 0
	for page := 1; page <= 3; page++ {
		goodsPayload := map[string]any{
			"token":       parsed.Token,
			"goods_type":  "card",
			"category_id": 0,
			"page":        page,
			"limit":       pageLimit,
		}
		if parsed.CategoryKey != "" {
			goodsPayload["category_key"] = parsed.CategoryKey
		}
		var goodsResp wzypGoodsListResp
		if err := postWzypJSON(ctx, client, parsed.Origin, shopURL, "/shopApi/Shop/goodsList", goodsPayload, &goodsResp); err != nil {
			if page == 1 {
				return nil, err
			}
			break
		}
		if goodsResp.Code != 1 {
			if page == 1 {
				return nil, fmt.Errorf("goods list code %d: %s", goodsResp.Code, goodsResp.Msg)
			}
			break
		}
		if page == 1 {
			totalGoods = goodsResp.Data.Total
		}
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
			limitCount := 1
			queryPasswordStatus := 0
			if item.Extend != nil {
				stockCount = item.Extend.StockCount
				showStockType = item.Extend.ShowStockType
				if item.Extend.LimitCount > 1 {
					limitCount = item.Extend.LimitCount
				}
				queryPasswordStatus = item.Extend.QueryPasswordStatus
			}
			allRawGoods = append(allRawGoods, RedeemShopGood{
				Key:                 key,
				Name:                name,
				Price:               float64(item.Price),
				MarketPrice:         float64(item.MarketPrice),
				Description:         cleanRedeemShopDescription(item.Description),
				CategoryID:          catID,
				CategoryName:        catName,
				StockCount:          stockCount,
				StockLabel:          formatRedeemShopStockLabel(stockCount, showStockType),
				InStock:             stockCount > 0,
				LimitCount:          limitCount,
				ContactFormat:       strings.TrimSpace(item.ContactFormat),
				QueryPasswordStatus: queryPasswordStatus,
				Link:                parsed.Origin + "/item/" + key,
			})
		}
		if len(goodsResp.Data.List) < pageLimit || (totalGoods > 0 && len(allRawGoods) >= totalGoods) {
			break
		}
	}

	// 动态同步发卡站启用的收款渠道（如支付宝 / 微信）
	channels := make([]RedeemShopChannel, 0, 4)
	var chanResp wzypChannelListResp
	if err := postWzypJSON(ctx, client, parsed.Origin, shopURL, "/shopApi/Shop/getUserChannel", map[string]any{"token": parsed.Token}, &chanResp); err == nil && chanResp.Code == 1 {
		for _, ch := range chanResp.Data {
			if ch.ID <= 0 || ch.Status == 0 {
				continue
			}
			label := strings.TrimSpace(ch.ShowName)
			if label == "" {
				label = strings.TrimSpace(ch.Name)
			}
			if label == "" {
				continue
			}
			payTypeName := ""
			if ch.PayType != nil {
				payTypeName = strings.TrimSpace(ch.PayType.Name)
			}
			channels = append(channels, RedeemShopChannel{
				ID:          ch.ID,
				Name:        label,
				Code:        strings.TrimSpace(ch.Code),
				PayTypeName: payTypeName,
				Brand:       detectChannelBrand(ch.Code, label+" "+payTypeName),
			})
		}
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

	now := time.Now().UTC()
	if totalGoods < len(allRawGoods) {
		totalGoods = len(allRawGoods)
	}
	return &RedeemShopCatalog{
		Supported:  true,
		Provider:   "wzyp",
		ShopURL:    shopURL,
		ShopName:   shopName,
		TotalGoods: totalGoods,
		Categories: categories,
		Channels:   channels,
		Goods:      allRawGoods,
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
