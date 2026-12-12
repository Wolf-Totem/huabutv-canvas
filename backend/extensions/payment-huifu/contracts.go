package paymenthuifu

import (
	"errors"
	"fmt"
	sdk "huabutv/backend/payment-sdk"
	"strconv"
	"strings"
)

type Config = sdk.Config
type Descriptor = sdk.Descriptor
type NotificationResponse = sdk.NotificationResponse
type CreateRequest = sdk.CreateRequest
type Checkout = sdk.Checkout
type QueryRequest = sdk.QueryRequest
type CloseRequest = sdk.CloseRequest
type Result = sdk.Result
type Notification = sdk.Notification
type BillRecord = sdk.BillRecord
type ProviderError = sdk.ProviderError

var ErrOrderNotFound = sdk.ErrOrderNotFound
var ErrTradeBillNotFound = sdk.ErrTradeBillNotFound

const (
	ProviderHuifuJspay       = "huifu-aggregate-native"
	PluginHuifuJspay         = "official-payment-huifu-jspay"
	ProviderHuifuWechatJspay = "huifu-wechat-native"
	PluginHuifuWechatJspay   = "official-payment-huifu-wechat-jspay"
	ProviderHuifuOverseas    = "huabu-huifu-alipay-overseas"
	PluginHuifuOverseas      = "huabu-payment-huifu-overseas"
)

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func formatFen(v int64) string { return fmt.Sprintf("%d.%02d", v/100, v%100) }
func parseYuanToFen(value string) (int64, error) {
	value = strings.TrimSpace(value)
	parts := strings.Split(value, ".")
	if len(parts) > 2 || strings.HasPrefix(value, "-") {
		return 0, errors.New("invalid amount")
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || yuan < 0 {
		return 0, errors.New("invalid amount")
	}
	fraction := ""
	if len(parts) == 2 {
		fraction = parts[1]
	}
	if len(fraction) > 2 || strings.ContainsAny(fraction, "+-") {
		return 0, errors.New("invalid amount precision")
	}
	fraction += strings.Repeat("0", 2-len(fraction))
	fen, err := strconv.ParseInt(fraction, 10, 64)
	if err != nil || yuan > ((1<<63-1)-fen)/100 {
		return 0, errors.New("invalid amount")
	}
	return yuan*100 + fen, nil
}
