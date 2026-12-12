// Package paymentmeta contains the Huifu order identity and verified ACK format.
package paymentmeta

import (
	"regexp"
	"strings"
	"time"
)

const OverseasProvider = "huabu-huifu-alipay-overseas"

var datedOrder = regexp.MustCompile(`^HF[0-9]{8}[a-f0-9]{22}$`)

func IsHuifuNative(provider string) bool {
	return provider == "huifu-aggregate-native" || provider == "huifu-wechat-native" || provider == OverseasProvider
}

// The upstream request date survives retries without adding a database column.
func MerchantOrderNo(provider, randomID string, now time.Time) string {
	if !IsHuifuNative(provider) || len(randomID) != 32 {
		return randomID
	}
	return "HF" + now.In(time.FixedZone("CST", 8*60*60)).Format("20060102") + randomID[:22]
}

func RequestDate(order string) string {
	if !datedOrder.MatchString(order) {
		return ""
	}
	date := order[2:10]
	if _, err := time.Parse("20060102", date); err != nil {
		return ""
	}
	return date
}

// The caller must have verified and durably accepted this exact order first.
func VerifiedACK(provider, order string) (string, bool) {
	if !IsHuifuNative(provider) || strings.TrimSpace(order) == "" {
		return "", false
	}
	return "RECV_ORD_ID_" + order, true
}
