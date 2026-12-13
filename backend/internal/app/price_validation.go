package app

import (
	"huabutv/backend/internal/billing"
	"huabutv/backend/internal/model"
)

const maxChannelModelTokenPriceMicrocredits = billing.MaxChannelModelTokenPriceMicrocredits

func validateTokenPrices(capability string, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) error {
	return billing.ValidateTokenPrices(capability, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}

func ValidateChannelModelPrice(billingMode string, capability string, protocol model.ChannelInterfaceType, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	return billing.ValidateChannelModelPrice(billingMode, capability, protocol, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}

func ValidatePriceTierPrice(tier *model.ChannelModelPriceTier, capability string, protocol model.ChannelInterfaceType) bool {
	return billing.ValidatePriceTierPrice(tier, capability, protocol)
}

func ComputePriceConfigured(billingMode string, capability string, protocol model.ChannelInterfaceType, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	return billing.ComputePriceConfigured(billingMode, capability, protocol, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}

func ComputeTierPriceConfigured(tier *model.ChannelModelPriceTier, capability string, protocol model.ChannelInterfaceType) bool {
	return billing.ComputeTierPriceConfigured(tier, capability, protocol)
}

func HasValidPrice(channelModel *model.ChannelModel) bool {
	return billing.HasValidPrice(channelModel)
}

func ValidateLogicalModelPrice(pricePolicy string, billingMode string, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	return billing.ValidateLogicalModelPrice(pricePolicy, billingMode, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}
