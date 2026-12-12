package paymenthuifu

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"huabutv/backend/extensions/paymentmeta"
)

const (
	huifuJspayPath             = "/v3/trade/payment/jspay"
	huifuScanpayQueryPath      = "/v3/trade/payment/scanpay/query"
	huifuScanpayClosePath      = "/v2/trade/payment/scanpay/close"
	huifuTradeTypeAlipayNative = "A_NATIVE"
	huifuTradeTypeWechatNative = "T_NATIVE"
	huifuProcessingCode        = "00000100"
	huifuJspayDefaultExpire    = 2 * time.Hour
	huifuJspayGoodsDescLimit   = 127
	huifuJspaySeqLimit         = 128
)

type huifuJspayChannel struct {
	tradeType  string
	name       string
	providerID string
	pluginID   string
	version    string
}

var (
	huifuAlipayNativeChannel = huifuJspayChannel{
		tradeType:  huifuTradeTypeAlipayNative,
		name:       "支付宝",
		providerID: ProviderHuifuJspay,
		pluginID:   PluginHuifuJspay,
		version:    "1.0.3",
	}
	huifuWechatNativeChannel = huifuJspayChannel{
		tradeType:  huifuTradeTypeWechatNative,
		name:       "斗拱微信正扫",
		providerID: ProviderHuifuWechatJspay,
		pluginID:   PluginHuifuWechatJspay,
		version:    "1.0.1",
	}
)

type HuifuJspayProvider struct {
	client   *http.Client
	now      func() time.Time
	baseURL  string
	channel  huifuJspayChannel
	overseas bool
}

func NewHuifuJspayProvider(client *http.Client) *HuifuJspayProvider {
	return newHuifuJspayProvider(client, huifuAlipayNativeChannel)
}

func NewHuifuWechatJspayProvider(client *http.Client) *HuifuJspayProvider {
	return newHuifuJspayProvider(client, huifuWechatNativeChannel)
}

func newHuifuJspayProvider(client *http.Client, channel huifuJspayChannel) *HuifuJspayProvider {
	if client == nil {
		client = http.DefaultClient
	}
	return &HuifuJspayProvider{client: client, now: time.Now, channel: channel}
}

func (p *HuifuJspayProvider) Descriptor() Descriptor {
	channel := p.channel
	if channel.providerID == "" {
		channel = huifuAlipayNativeChannel
	}
	icon := "assets/icon.svg"
	if channel.tradeType == huifuTradeTypeAlipayNative {
		icon = "brand:alipay"
	}
	return Descriptor{
		ID: channel.providerID, PluginID: channel.pluginID, PluginVersion: channel.version,
		Name: channel.name, Icon: icon, CheckoutMode: "qr_code",
		IdentityFields: []string{"sysId", "huifuId"},
		NotificationSuccess: NotificationResponse{
			Status: 200, ContentType: "text/plain; charset=utf-8", Body: "RECV_ORD_ID_",
		},
		NotificationFailure: NotificationResponse{
			Status: 400, ContentType: "text/plain; charset=utf-8", Body: "fail",
		},
	}
}

func (p *HuifuJspayProvider) ValidateConfig(config Config) error {
	for _, key := range []string{"sysId", "productId", "huifuId", "merchantPrivateKey", "huifuPublicKey", "gateway"} {
		if strings.TrimSpace(config[key]) == "" {
			return fmt.Errorf("斗拱聚合正扫配置缺少 %s", key)
		}
	}
	if _, err := parseRSAPrivateKey(config["merchantPrivateKey"]); err != nil {
		return fmt.Errorf("斗拱商户私钥无效：%w", err)
	}
	if _, err := parseRSAPublicKey(config["huifuPublicKey"]); err != nil {
		return fmt.Errorf("斗拱汇付公钥无效：%w", err)
	}
	if _, err := huifuGatewayOrigin(config); err != nil {
		return err
	}
	return p.validateDeployment(config)
}

func (p *HuifuJspayProvider) CreateOrder(ctx context.Context, config Config, request CreateRequest) (Checkout, error) {
	if err := p.ValidateConfig(config); err != nil {
		return Checkout{}, err
	}
	if request.AmountFen <= 0 || request.Currency != "CNY" || request.MerchantOrderNo == "" || request.NotifyURL == "" {
		return Checkout{}, errors.New("斗拱聚合正扫下单参数无效")
	}
	notifyURL, err := p.notifyURL(config, request.NotifyURL)
	if err != nil {
		return Checkout{}, err
	}
	now := p.now().In(huifuLocation())
	reqDate := paymentmeta.RequestDate(request.MerchantOrderNo)
	if reqDate == "" {
		reqDate = now.Format("20060102")
	}
	goodsDesc := huifuTruncate(request.Description, huifuJspayGoodsDescLimit)
	if goodsDesc == "" {
		goodsDesc = "钱包支付"
	}
	data := map[string]string{
		"req_date":   reqDate,
		"req_seq_id": huifuTruncate(request.MerchantOrderNo, huifuJspaySeqLimit),
		"huifu_id":   strings.TrimSpace(config["huifuId"]),
		"trans_amt":  formatFen(request.AmountFen),
		"goods_desc": goodsDesc,
		"trade_type": p.tradeType(),
		"notify_url": notifyURL,
	}
	if !request.ExpiresAt.IsZero() {
		data["time_expire"] = request.ExpiresAt.In(huifuLocation()).Format("20060102150405")
	}
	var envelope huifuEnvelope
	if err := p.call(ctx, config, huifuJspayPath, data, &envelope); err != nil {
		return Checkout{}, err
	}
	if envelope.Data.RespCode != huifuSuccessCode && envelope.Data.RespCode != huifuProcessingCode {
		return Checkout{}, huifuBusinessError(envelope.Data.RespCode, envelope.Data.RespDesc)
	}
	qrCode := strings.TrimSpace(envelope.Data.QrCode)
	if qrCode == "" {
		return Checkout{}, errors.New("斗拱聚合正扫未返回 qr_code")
	}
	if !p.validQrCode(qrCode) {
		if p.tradeType() == huifuTradeTypeWechatNative {
			return Checkout{}, errors.New("斗拱微信正扫 qr_code 不是有效支付链接")
		}
		return Checkout{}, errors.New("斗拱聚合正扫 qr_code 不是有效 http(s) 地址")
	}
	expiresAt := now.Add(huifuJspayDefaultExpire)
	if parsed, err := time.ParseInLocation("20060102150405", strings.TrimSpace(envelope.Data.TimeExpire), huifuLocation()); err == nil {
		expiresAt = parsed
	} else if !request.ExpiresAt.IsZero() {
		expiresAt = request.ExpiresAt
	}
	return Checkout{Mode: "qr_code", Value: qrCode, ExpiresAt: expiresAt}, nil
}

func (p *HuifuJspayProvider) QueryOrder(ctx context.Context, config Config, request QueryRequest) (Result, error) {
	if err := p.ValidateConfig(config); err != nil {
		return Result{}, err
	}
	if strings.TrimSpace(request.MerchantOrderNo) == "" {
		return Result{}, errors.New("斗拱聚合正扫查单缺少商户订单号")
	}
	order, err := p.queryOriginal(ctx, config, request.MerchantOrderNo, request.CreatedAt)
	if err != nil {
		if request.Closing && errors.Is(err, ErrOrderNotFound) {
			return p.queryMissingClosure(ctx, config, request.MerchantOrderNo, request.CreatedAt)
		}
		return Result{}, err
	}
	result := originalHuifuResult(config, request.MerchantOrderNo, order)
	if !request.Closing || result.Paid || result.Closed {
		return result, nil
	}
	closed, err := p.queryClosure(ctx, config, request.MerchantOrderNo, order.OrgReqDate, result)
	if errors.Is(err, ErrOrderNotFound) {
		result.ProviderStatus = "CLOSE_PENDING"
		return result, nil
	}
	return closed, err
}

func (p *HuifuJspayProvider) VerifyNotification(_ context.Context, config Config, _ http.Header, rawBody []byte) (Notification, error) {
	if err := p.ValidateConfig(config); err != nil {
		return Notification{}, err
	}
	return huifuVerifyNotification(config, rawBody)
}

func (p *HuifuJspayProvider) queryOriginal(ctx context.Context, config Config, merchantOrderNo string, createdAt time.Time) (huifuData, error) {
	dates := p.requestDates(merchantOrderNo, createdAt)
	var last error
	for _, orgDate := range dates {
		data := map[string]string{
			"huifu_id":       strings.TrimSpace(config["huifuId"]),
			"org_req_date":   orgDate,
			"org_req_seq_id": huifuTruncate(merchantOrderNo, huifuJspaySeqLimit),
		}
		var envelope huifuEnvelope
		if err := p.call(ctx, config, huifuScanpayQueryPath, data, &envelope); err != nil {
			if errors.Is(err, ErrOrderNotFound) {
				last = err
				continue
			}
			return huifuData{}, err
		}
		if envelope.Data.RespCode == "23000001" || envelope.Data.RespCode == "20000004" || envelope.Data.RespCode == "99010003" {
			last = fmt.Errorf("%w: %s", ErrOrderNotFound, envelope.Data.RespDesc)
			continue
		}
		if envelope.Data.RespCode != huifuSuccessCode && envelope.Data.RespCode != huifuProcessingCode {
			return huifuData{}, huifuBusinessError(envelope.Data.RespCode, envelope.Data.RespDesc)
		}
		if (envelope.Data.HuifuID != "" && envelope.Data.HuifuID != strings.TrimSpace(config["huifuId"])) || (envelope.Data.ReqSeqID != "" && envelope.Data.ReqSeqID != merchantOrderNo) || (envelope.Data.OrgReqSeqID != "" && envelope.Data.OrgReqSeqID != merchantOrderNo) || (envelope.Data.OrgReqDate != "" && envelope.Data.OrgReqDate != orgDate) {
			return huifuData{}, errors.New("汇付交易查询的商户或订单标识不匹配")
		}
		if envelope.Data.OrgReqDate == "" {
			envelope.Data.OrgReqDate = orgDate
		}
		return envelope.Data, nil
	}
	if last == nil {
		last = ErrOrderNotFound
	}
	return huifuData{}, last
}

func (p *HuifuJspayProvider) call(ctx context.Context, config Config, path string, data map[string]string, output *huifuEnvelope) error {
	origin, err := p.origin(config)
	if err != nil {
		return err
	}
	client, cleanup, err := p.httpClient(config)
	if err != nil {
		return err
	}
	defer cleanup()
	return huifuCall(ctx, client, origin, config, path, data, output)
}

func (p *HuifuJspayProvider) origin(config Config) (string, error) {
	if strings.TrimSpace(p.baseURL) != "" {
		return strings.TrimRight(p.baseURL, "/"), nil
	}
	return huifuGatewayOrigin(config)
}

func (p *HuifuJspayProvider) tradeType() string {
	if p != nil && strings.TrimSpace(p.channel.tradeType) != "" {
		return p.channel.tradeType
	}
	return huifuTradeTypeAlipayNative
}

func (p *HuifuJspayProvider) validQrCode(value string) bool {
	value = strings.TrimSpace(value)
	if value == "" {
		return false
	}
	if p.tradeType() == huifuTradeTypeWechatNative && strings.HasPrefix(value, "weixin://") {
		return len(value) > len("weixin://")
	}
	parsed, err := url.ParseRequestURI(value)
	if err != nil {
		return false
	}
	return parsed.Scheme == "https" || parsed.Scheme == "http"
}
