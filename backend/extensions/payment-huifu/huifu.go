package paymenthuifu

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	huifuDefaultGateway    = "https://api.huifu.com"
	huifuPreorderPath      = "/v2/trade/hosting/payment/preorder"
	huifuQueryPath         = "/v2/trade/hosting/payment/queryorderinfo"
	huifuClosePath         = "/v2/trade/hosting/payment/close"
	huifuPreorderTypeH5    = "1"
	huifuRequestTypeH5     = "M"
	huifuSuccessCode       = "00000000"
	huifuTransSuccess      = "S"
	huifuCloseSuccess      = "S"
	huifuDefaultExpire     = 10 * time.Minute
	huifuGoodsDescLimit    = 40
	huifuProjectTitleLimit = 64
	huifuSeqLimit          = 64
)

func huifuCall(ctx context.Context, client *http.Client, origin string, config Config, path string, data map[string]string, output *huifuEnvelope) error {
	payload, err := huifuSignedPayload(config, data)
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, origin+path, bytes.NewReader(payload))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := client.Do(request)
	if err != nil {
		return &ProviderError{Code: "huifu_transport_error", Message: "斗拱网络请求失败", Temporary: true, Cause: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return &ProviderError{Code: "huifu_response_read_error", Message: "读取斗拱响应失败", Temporary: true, Cause: err}
	}
	if response.StatusCode == 404 {
		return &ProviderError{Code: "huifu_endpoint_not_found", Message: "汇付接口路径不存在，不能据此关闭订单"}
	}
	if response.StatusCode == 922 || response.StatusCode == 40002 {
		return errors.New("斗拱验签失败")
	}
	if response.StatusCode != http.StatusOK {
		return &ProviderError{Code: "huifu_http_error", Message: "斗拱接口返回失败", Temporary: response.StatusCode >= 500}
	}
	envelope, err := huifuParseAndVerifyResponse(config, body)
	if err != nil {
		return err
	}
	if output != nil {
		*output = envelope
	}
	return nil
}

type huifuEnvelope struct {
	SysID     string    `json:"sys_id"`
	ProductID string    `json:"product_id"`
	Sign      string    `json:"sign"`
	Data      huifuData `json:"data"`
}

type huifuData struct {
	RespCode     string          `json:"resp_code"`
	RespDesc     string          `json:"resp_desc"`
	ReqDate      string          `json:"req_date"`
	ReqSeqID     string          `json:"req_seq_id"`
	HuifuID      string          `json:"huifu_id"`
	JumpURL      string          `json:"jump_url"`
	PreOrderID   string          `json:"pre_order_id"`
	TimeExpire   string          `json:"time_expire"`
	OrgReqDate   string          `json:"org_req_date"`
	OrgReqSeqID  string          `json:"org_req_seq_id"`
	OrgHfSeqID   string          `json:"org_hf_seq_id"`
	HfSeqID      string          `json:"hf_seq_id"`
	QrCode       string          `json:"qr_code"`
	TransStat    string          `json:"trans_stat"`
	TransAmt     string          `json:"trans_amt"`
	TransTime    string          `json:"trans_time"`
	EndTime      string          `json:"end_time"`
	CloseStat    string          `json:"close_stat"`
	OrgTransStat string          `json:"org_trans_stat"`
	OrderStat    string          `json:"order_stat"`
	FileDetails  []huifuBillFile `json:"file_details"`
	TaskDetails  []huifuBillTask `json:"task_details"`
}

type huifuNotifyPayload struct {
	RespCode        string `json:"resp_code"`
	HuifuID         string `json:"huifu_id"`
	ReqSeqID        string `json:"req_seq_id"`
	ReqDate         string `json:"req_date"`
	HfSeqID         string `json:"hf_seq_id"`
	TransAmt        string `json:"trans_amt"`
	TransStat       string `json:"trans_stat"`
	EndTime         string `json:"end_time"`
	TransFinishTime string `json:"trans_finish_time"`
}

func huifuSignedPayload(config Config, data map[string]string) ([]byte, error) {
	privateKey, err := parseRSAPrivateKey(config["merchantPrivateKey"])
	if err != nil {
		return nil, err
	}
	dataObject := stringMapToAny(data)
	content, err := huifuJSONSignText(dataObject)
	if err != nil {
		return nil, err
	}
	signature, err := rsaSHA256Sign(privateKey, []byte(content))
	if err != nil {
		return nil, err
	}
	envelope := map[string]any{
		"sys_id":     strings.TrimSpace(config["sysId"]),
		"product_id": strings.TrimSpace(config["productId"]),
		"sign":       signature,
		"data":       dataObject,
	}
	text, err := huifuJSONSignText(envelope)
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

func huifuJSON(value any) ([]byte, error) {
	text, err := huifuJSONSignText(value)
	if err != nil {
		return nil, err
	}
	return []byte(text), nil
}

// huifuJSONSignText 与官方 Go SDK FormatSignSrcText 一致：对对象做 json.Marshal，
// 再把 < > & 的 \u003c 转义还原，作为 SHA256WithRSA 原文。
func huifuJSONSignText(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	content := string(raw)
	content = strings.ReplaceAll(content, "\\u003c", "<")
	content = strings.ReplaceAll(content, "\\u003e", ">")
	content = strings.ReplaceAll(content, "\\u0026", "&")
	return content, nil
}

func huifuParseAndVerifyResponse(config Config, body []byte) (huifuEnvelope, error) {
	var wire struct {
		SysID     string          `json:"sys_id"`
		ProductID string          `json:"product_id"`
		Sign      string          `json:"sign"`
		Data      json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return huifuEnvelope{}, fmt.Errorf("解析斗拱响应：%w", err)
	}
	if strings.TrimSpace(wire.Sign) == "" {
		return huifuEnvelope{}, errors.New("汇付同步响应缺少签名")
	}
	{
		publicKey, err := parseRSAPublicKey(config["huifuPublicKey"])
		if err != nil {
			return huifuEnvelope{}, err
		}
		content := string(wire.Data)
		content = strings.ReplaceAll(content, "\\u003c", "<")
		content = strings.ReplaceAll(content, "\\u003e", ">")
		content = strings.ReplaceAll(content, "\\u0026", "&")
		if err := rsaSHA256Verify(publicKey, []byte(content), wire.Sign); err != nil {
			return huifuEnvelope{}, err
		}
	}
	var data huifuData
	if len(bytes.TrimSpace(wire.Data)) > 0 {
		if err := json.Unmarshal(wire.Data, &data); err != nil {
			return huifuEnvelope{}, fmt.Errorf("解析斗拱响应 data：%w", err)
		}
	}
	return huifuEnvelope{SysID: wire.SysID, ProductID: wire.ProductID, Sign: wire.Sign, Data: data}, nil
}

func huifuScalar(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	case json.Number:
		return typed.String()
	case float64:
		if typed == float64(int64(typed)) {
			return strconv.FormatInt(int64(typed), 10)
		}
		return strconv.FormatFloat(typed, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(typed)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return ""
		}
		return string(encoded)
	}
}

func stringMapToAny(input map[string]string) map[string]any {
	out := make(map[string]any, len(input))
	for key, value := range input {
		out[key] = value
	}
	return out
}

func huifuResult(merchantOrderNo string, data huifuData) Result {
	amount, _ := parseYuanToFen(data.TransAmt)
	paid := data.TransStat == huifuTransSuccess || data.OrderStat == "1"
	closed := data.CloseStat == huifuCloseSuccess
	return Result{
		MerchantOrderNo: merchantOrderNo,
		ProviderTradeNo: firstNonEmpty(data.OrgHfSeqID, data.HfSeqID, data.PreOrderID),
		ProviderStatus:  firstNonEmpty(data.TransStat, data.CloseStat, data.RespCode),
		AmountFen:       amount,
		Currency:        "CNY",
		Paid:            paid,
		Closed:          closed && !paid,
		PaidAt:          parseHuifuDateTime(data.EndTime, data.TransTime),
	}
}

func huifuBusinessError(code, desc string) error {
	message := strings.TrimSpace(desc)
	if message == "" {
		message = "斗拱业务请求失败"
	}
	if code == "20000004" || code == "99010003" || code == "23000001" {
		return fmt.Errorf("%w: %s", ErrOrderNotFound, message)
	}
	return &ProviderError{Code: code, Message: message}
}

func huifuGatewayOrigin(config Config) (string, error) {
	raw := strings.TrimSpace(config["gateway"])
	if raw == "" {
		raw = huifuDefaultGateway
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Scheme != "https" || parsed.Host == "" || parsed.User != nil {
		return "", errors.New("斗拱 gateway 必须是 https 地址")
	}
	return strings.TrimRight(parsed.Scheme+"://"+parsed.Host, "/"), nil
}

func huifuValidateNotifyURL(raw string) error {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return errors.New("斗拱 notify_url 必须是 http 或 https 地址")
	}
	if parsed.RawQuery != "" {
		return errors.New("斗拱 notify_url 不能带查询参数")
	}
	return nil
}

func huifuNewSeq(prefix, merchantOrderNo string, now time.Time) string {
	// A time rounded to seconds collides across concurrent retries and processes.
	seq := prefix + now.Format("150405") + rand.Text()
	return huifuTruncate(seq, huifuSeqLimit)
}

func huifuTruncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func huifuLocation() *time.Location {
	return time.FixedZone("CST", 8*60*60)
}

func huifuVerifyNotification(config Config, rawBody []byte) (Notification, error) {
	values, err := parseHuifuNotification(rawBody)
	if err != nil {
		return Notification{}, err
	}
	respData := strings.TrimSpace(firstNonEmpty(values["resp_data"], values["data"]))
	sign := strings.TrimSpace(values["sign"])
	if respData == "" || sign == "" {
		return Notification{}, errors.New("斗拱异步通知缺少 resp_data 或 sign")
	}
	publicKey, err := parseRSAPublicKey(config["huifuPublicKey"])
	if err != nil {
		return Notification{}, err
	}
	if err := rsaSHA256Verify(publicKey, []byte(respData), sign); err != nil {
		return Notification{}, err
	}
	var payload huifuNotifyPayload
	if err := json.Unmarshal([]byte(respData), &payload); err != nil {
		return Notification{}, fmt.Errorf("解析斗拱异步通知：%w", err)
	}
	if strings.TrimSpace(payload.HuifuID) != strings.TrimSpace(config["huifuId"]) {
		return Notification{}, errors.New("斗拱异步通知商户号不匹配")
	}
	merchantOrderNo := strings.TrimSpace(payload.ReqSeqID)
	if merchantOrderNo == "" {
		return Notification{}, errors.New("斗拱异步通知缺少 req_seq_id")
	}
	amount, err := parseYuanToFen(payload.TransAmt)
	if err != nil {
		return Notification{}, errors.New("斗拱异步通知金额无效")
	}
	paid := payload.TransStat == huifuTransSuccess
	eventID := firstNonEmpty(payload.HfSeqID, merchantOrderNo) + ":" + payload.TransStat
	return Notification{
		EventID: eventID,
		Result: Result{
			MerchantOrderNo: merchantOrderNo,
			ProviderTradeNo: strings.TrimSpace(payload.HfSeqID),
			ProviderStatus:  firstNonEmpty(payload.TransStat, payload.RespCode),
			AmountFen:       amount,
			Currency:        "CNY",
			Paid:            paid,
			PaidAt:          parseHuifuDateTime(payload.EndTime, payload.TransFinishTime),
		},
	}, nil
}

func parseHuifuNotification(rawBody []byte) (map[string]string, error) {
	trimmed := bytes.TrimSpace(rawBody)
	if len(trimmed) == 0 {
		return nil, errors.New("斗拱异步通知为空")
	}
	if trimmed[0] == '{' {
		var object map[string]any
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return nil, err
		}
		out := make(map[string]string, len(object))
		for key, value := range object {
			out[key] = huifuScalar(value)
		}
		return out, nil
	}
	values, err := url.ParseQuery(string(trimmed))
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(values))
	for key := range values {
		out[key] = values.Get(key)
	}
	return out, nil
}

func parseHuifuDateTime(primary, fallback string) time.Time {
	for _, value := range []string{primary, fallback} {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if parsed, err := time.ParseInLocation("20060102150405", value, huifuLocation()); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
