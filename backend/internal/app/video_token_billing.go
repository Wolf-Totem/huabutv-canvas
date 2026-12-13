package app

import "huabutv/backend/internal/billing"

type VideoTokenEstimate = billing.VideoTokenEstimate

func estimateArkVideoTokens(input map[string]any) tokenBillingEstimate {
	detail, err := estimateArkVideoTokenUsage(input)
	if err != nil {
		return tokenBillingEstimate{Err: err}
	}
	return tokenBillingEstimate{OutputTokens: detail.ReservedTokens, Video: detail}
}

func estimateArkVideoTokenUsage(input map[string]any) (*VideoTokenEstimate, error) {
	return billing.EstimateArkVideoTokenUsage(input)
}

func videoReferenceMillis(raw any) (int64, bool, error) {
	return billing.VideoReferenceMillis(raw)
}

func arkVideoBillingDimensions(resolution, ratio, modelName string) (billing.VideoDimensions, bool, error) {
	return billing.ArkVideoBillingDimensions(resolution, ratio, modelName)
}
