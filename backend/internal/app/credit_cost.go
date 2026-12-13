package app

import (
	"huabutv/backend/internal/billing"
	"huabutv/backend/internal/model"
)

func validateCreditCostPricing(capability, billingMode string, cost model.CreditCostPricing) error {
	return billing.ValidateCreditCostPricing(capability, billingMode, cost)
}

func snapshotCreditCost(order *model.BillingOrder, tier *model.ChannelModelPriceTier, quantity int64, estimate tokenBillingEstimate) {
	billing.SnapshotCreditCost(order, tier, quantity, estimate.Video)
}

func billingCreditCost(order model.BillingOrder) (*int64, error) {
	return billing.CreditCost(order)
}
