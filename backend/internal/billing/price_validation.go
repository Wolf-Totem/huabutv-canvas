package billing

import (
	"huabutv/backend/internal/imagebilling"
	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/model"
)

func ValidateTokenPrices(capability string, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) error {
	if inputPrice < 0 || outputPrice < 0 || cachedPrice < 0 || cacheWritePrice < 0 {
		return kernel.BadAuthRequest("模型积分价格不能小于 0")
	}
	if capability == "video" && (inputPrice != 0 || cachedPrice != 0 || cacheWritePrice != 0) {
		return kernel.BadAuthRequest("视频 Token 仅按视频用量计费，输入和缓存 Token 价格必须为 0")
	}
	if inputPrice > MaxChannelModelTokenPriceMicrocredits || outputPrice > MaxChannelModelTokenPriceMicrocredits || cachedPrice > MaxChannelModelTokenPriceMicrocredits || cacheWritePrice > MaxChannelModelTokenPriceMicrocredits {
		return kernel.BadAuthRequest("Token 每百万用量价格不能超过 1,000,000 积分")
	}
	return nil
}

// ValidateChannelModelPrice 校验渠道模型价格配置的有效性，根据 billingMode 检查必要的价格字段。
func ValidateChannelModelPrice(billingMode string, capability string, protocol model.ChannelInterfaceType, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	switch billingMode {
	case "fixed_request":
		return unitPrice >= 0
	case "per_second":
		return unitPrice >= 0
	case "token":
		if ValidateTokenPrices(capability, inputPrice, outputPrice, cachedPrice, cacheWritePrice) != nil {
			return false
		}
		if capability == "video" {
			return true
		}
		if capability != "" && capability != "text" && !(capability == "audio" && protocol == model.ChannelInterfaceEvoLinkQwenAudioTTS) {
			return false
		}
		return true
	default:
		return false
	}
}

// ValidatePriceTierPrice 校验价格档的价格配置有效性。
func ValidatePriceTierPrice(tier *model.ChannelModelPriceTier, capability string, protocol model.ChannelInterfaceType) bool {
	if tier == nil {
		return false
	}
	if tier.BillingMode == imagebilling.Mode {
		return capability == "image" && imagebilling.Validate(tier.ImagePricing) == nil
	}
	return ValidateChannelModelPrice(tier.BillingMode, capability, protocol, tier.UnitPriceMicrocredits, tier.InputTokenPriceMicrocredits, tier.OutputTokenPriceMicrocredits, tier.CachedTokenPriceMicrocredits, tier.CacheWriteTokenPriceMicrocredits)
}

func ComputePriceConfigured(billingMode string, capability string, protocol model.ChannelInterfaceType, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	return ValidateChannelModelPrice(billingMode, capability, protocol, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}

func ComputeTierPriceConfigured(tier *model.ChannelModelPriceTier, capability string, protocol model.ChannelInterfaceType) bool {
	if tier == nil {
		return false
	}
	return ValidatePriceTierPrice(tier, capability, protocol)
}

// HasValidPrice 检查渠道模型是否有有效价格（有价格档时至少一个启用且价格有效）。
func HasValidPrice(channelModel *model.ChannelModel) bool {
	if channelModel == nil {
		return false
	}
	if len(channelModel.PriceTiers) > 0 {
		for _, tier := range channelModel.PriceTiers {
			if tier.Enabled && tier.PriceConfigured && ValidatePriceTierPrice(&tier, channelModel.Capability, channelModel.Protocol) {
				return true
			}
		}
		return false
	}
	return channelModel.PriceConfigured && ValidateChannelModelPrice(channelModel.BillingMode, channelModel.Capability, channelModel.Protocol, channelModel.UnitPriceMicrocredits, channelModel.InputTokenPriceMicrocredits, channelModel.OutputTokenPriceMicrocredits, channelModel.CachedTokenPriceMicrocredits, channelModel.CacheWriteTokenPriceMicrocredits)
}

// ValidateLogicalModelPrice 校验前台模型的价格配置。
func ValidateLogicalModelPrice(pricePolicy string, billingMode string, unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice int64) bool {
	if pricePolicy == "channel" {
		return true
	}
	return ValidateChannelModelPrice(billingMode, "", "", unitPrice, inputPrice, outputPrice, cachedPrice, cacheWritePrice)
}
