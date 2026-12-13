package billing

import (
	"math"
	"testing"

	"huabutv/backend/internal/model"
)

func TestCreditPolicyValidationAndCreditAmount(t *testing.T) {
	if err := ValidateCreditPolicy(DefaultCreditPolicy()); err != nil {
		t.Fatalf("DefaultCreditPolicy should be valid: %v", err)
	}
	if err := ValidateCreditPolicy(CreditPolicy{SignupBonusMicrocredits: -1, DefaultMultiplierBPS: 10_000}); err == nil {
		t.Fatal("expected negative signup bonus to fail")
	}
	if err := ValidateCreditPolicy(CreditPolicy{DefaultMultiplierBPS: 0}); err == nil {
		t.Fatal("expected zero default multiplier to fail")
	}

	// 向上取整（避免少扣积分）
	amount, err := CreditAmount(1, 1, 10_001)
	if err != nil || amount != 2 {
		t.Fatalf("CreditAmount(1, 1, 10001) = (%d, %v), want (2, nil)", amount, err)
	}
	if _, err := CreditAmount(math.MaxInt64/2, 4, 10_000); err == nil {
		t.Fatal("expected overflow error")
	}
}

func TestEstimateArkVideoTokenUsage(t *testing.T) {
	est, err := EstimateArkVideoTokenUsage(map[string]any{
		"config": map[string]any{
			"videoSeconds":     "5",
			"vquality":         "720p",
			"size":             "16:9",
			"providerModelKey": "doubao-seedance-2-0",
		},
	})
	if err != nil {
		t.Fatalf("EstimateArkVideoTokenUsage failed: %v", err)
	}
	// 5 * 1280 * 720 * 24 / 1024 = 108000
	if est.FormulaTokens != 108_000 || est.ReservedTokens != 118_800 || est.DimensionsEstimated {
		t.Fatalf("unexpected estimate: %+v", est)
	}
}

func TestCreditCostSnapshotAndCalculation(t *testing.T) {
	order := model.BillingOrder{
		Status:     model.BillingStatusSettled,
		Capability: "video",
	}
	tier := &model.ChannelModelPriceTier{
		BillingMode: "per_second",
		CostPricing: model.CreditCostPricing{
			Configured:            true,
			UnitPriceMicrocredits: 250_000,
		},
	}
	SnapshotCreditCost(&order, tier, 8, nil)
	got, err := CreditCost(order)
	if err != nil || got == nil || *got != 2_000_000 {
		t.Fatalf("CreditCost = (%v, %v), want 2000000", got, err)
	}

	// 未结算订单不编造金额
	order.Status = model.BillingStatusReserved
	if gotPending, err := CreditCost(order); err != nil || gotPending != nil {
		t.Fatalf("expected nil cost for unsettled order, got (%v, %v)", gotPending, err)
	}
}
