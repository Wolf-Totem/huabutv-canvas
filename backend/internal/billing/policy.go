package billing

import (
	"errors"
	"fmt"
	"strings"

	"huabutv/backend/internal/kernel"
)

// CreditScale 定义 1 积分对应的微积分精度（1_000_000 = 1 积分），全程使用整数结算杜绝浮点误差。
const (
	CreditScale                           int64 = 1_000_000
	MaxChannelModelTokenPriceMicrocredits int64 = int64(1_000_000) * CreditScale
)

type CreditPolicy struct {
	SignupBonusMicrocredits  int64            `json:"signupBonusMicrocredits"`
	CheckinBonusMicrocredits int64            `json:"checkinBonusMicrocredits"`
	DefaultMultiplierBPS     int64            `json:"defaultMultiplierBasisPoints"`
	ModelMultiplierBPS       map[string]int64 `json:"modelMultiplierBasisPoints"`
}

type PublicCreditPolicy struct {
	SignupBonusMicrocredits  int64 `json:"signupBonusMicrocredits"`
	CheckinBonusMicrocredits int64 `json:"checkinBonusMicrocredits"`
	CheckedInToday           bool  `json:"checkedInToday"`
}

func DefaultCreditPolicy() CreditPolicy {
	return CreditPolicy{
		SignupBonusMicrocredits:  0,
		CheckinBonusMicrocredits: 0,
		DefaultMultiplierBPS:     10_000,
		ModelMultiplierBPS:       map[string]int64{},
	}
}

func ValidateCreditPolicy(policy CreditPolicy) error {
	if policy.SignupBonusMicrocredits < 0 || policy.CheckinBonusMicrocredits < 0 {
		return kernel.BadAuthRequest("注册和签到奖励不能小于 0")
	}
	if policy.SignupBonusMicrocredits > 1_000_000*CreditScale || policy.CheckinBonusMicrocredits > 100_000*CreditScale {
		return kernel.BadAuthRequest("积分奖励超出允许范围")
	}
	if policy.DefaultMultiplierBPS <= 0 || policy.DefaultMultiplierBPS > 1_000_000 {
		return kernel.BadAuthRequest("默认模型倍率必须在 0.0001-100 之间")
	}
	for modelKey, multiplier := range policy.ModelMultiplierBPS {
		if strings.TrimSpace(modelKey) == "" || multiplier <= 0 || multiplier > 1_000_000 {
			return kernel.BadAuthRequest("模型倍率配置无效")
		}
	}
	return nil
}

// CreditAmount 单价、数量和倍率全程使用整数并向上取整，避免浮点误差造成少扣积分。
func CreditAmount(unitPrice int64, quantity int64, multiplierBPS int64) (int64, error) {
	if unitPrice < 0 || quantity <= 0 || multiplierBPS <= 0 {
		return 0, errors.New("积分计费参数无效")
	}
	if unitPrice > (1<<63-1)/quantity {
		return 0, errors.New("积分计费金额溢出")
	}
	base := unitPrice * quantity
	if base > ((1<<63-1)-9_999)/multiplierBPS {
		return 0, errors.New("积分计费金额溢出")
	}
	amount := (base*multiplierBPS + 9_999) / 10_000
	if amount < 0 {
		return 0, fmt.Errorf("积分计费金额无效：%d", amount)
	}
	return amount, nil
}
