package service

import (
	"time"

	"huabutv/backend/internal/app"
	"huabutv/backend/internal/model"
)

// 本文件收口原 27 个碎片化 aliases_*.go 中的全部常量与函数转发。
const (
	AgentAvatarBundleMaxBytes          = app.AgentAvatarBundleMaxBytes
	AnnouncementImageMaxBytes          = app.AnnouncementImageMaxBytes
	AppearanceAssetDarkLogo            = app.AppearanceAssetDarkLogo
	AppearanceAssetLogo                = app.AppearanceAssetLogo
	AppearanceAssetPoster              = app.AppearanceAssetPoster
	AppearanceAssetVideo               = app.AppearanceAssetVideo
	AssetSourceCanvas                  = app.AssetSourceCanvas
	AssetSourceUploaded                = app.AssetSourceUploaded
	CodeBadGateway                     = app.CodeBadGateway
	CodeConflict                       = app.CodeConflict
	CodeForbidden                      = app.CodeForbidden
	CodeIdempotencyConflict            = app.CodeIdempotencyConflict
	CodeInternal                       = app.CodeInternal
	CodeInvalidArgument                = app.CodeInvalidArgument
	CodeNotFound                       = app.CodeNotFound
	CodeOK                             = app.CodeOK
	CodeQuotaExceeded                  = app.CodeQuotaExceeded
	CodeRateLimited                    = app.CodeRateLimited
	CodeTimeout                        = app.CodeTimeout
	CodeTooManyRequests                = app.CodeTooManyRequests
	CodeUnauthorized                   = app.CodeUnauthorized
	CodeUnavailable                    = app.CodeUnavailable
	CreditScale                        = app.CreditScale
	CustomRelayHeadersHeader           = app.CustomRelayHeadersHeader
	DefaultOutboundUserAgent           = app.DefaultOutboundUserAgent
	DrawingEngineExcalidraw            = app.DrawingEngineExcalidraw
	DrawingEngineTldraw                = app.DrawingEngineTldraw
	ErrCodeInvalidModelSelection       = app.ErrCodeInvalidModelSelection
	ErrCodeModelCapabilityNotSupported = app.ErrCodeModelCapabilityNotSupported
	ErrCodeModelCatalogMismatch        = app.ErrCodeModelCatalogMismatch
	ErrCodeModelPriceNotConfigured     = app.ErrCodeModelPriceNotConfigured
	ErrCodeModelRouteUnavailable       = app.ErrCodeModelRouteUnavailable
	ErrCodeProviderRequestFailed       = app.ErrCodeProviderRequestFailed
	FeatureCredits                     = app.FeatureCredits
	FeatureCustomChannels              = app.FeatureCustomChannels
	FeatureEcommerce                   = app.FeatureEcommerce
	FeatureEcommerceVideo              = app.FeatureEcommerceVideo
	FeatureFrontendModels              = app.FeatureFrontendModels
	FeatureImageWorkbench              = app.FeatureImageWorkbench
	FeatureInspirationSources          = app.FeatureInspirationSources
	FeaturePluginCenter                = app.FeaturePluginCenter
	FeatureShortDrama                  = app.FeatureShortDrama
	FeatureSystemPlugins               = app.FeatureSystemPlugins
	FeatureTaskCenter                  = app.FeatureTaskCenter
	FeatureTeams                       = app.FeatureTeams
	FeatureTimelineTranscription       = app.FeatureTimelineTranscription
	FeatureVideoWorkbench              = app.FeatureVideoWorkbench
	Live2DMaxBytes                     = app.Live2DMaxBytes
	ModelCatalogSourceSystem           = app.ModelCatalogSourceSystem
	PaymentPluginAlipayPage            = app.PaymentPluginAlipayPage
	PaymentPluginWeChatNative          = app.PaymentPluginWeChatNative
	PaymentProviderAlipay              = app.PaymentProviderAlipay
	PaymentProviderWeChat              = app.PaymentProviderWeChat
	PluginAIArtCritique                = app.PluginAIArtCritique
	PluginConfigurationNone            = app.PluginConfigurationNone
	PluginConfigurationSystem          = app.PluginConfigurationSystem
	PluginConfigurationUser            = app.PluginConfigurationUser
	PluginEagleAssetConnector          = app.PluginEagleAssetConnector
	PluginKindApplication              = app.PluginKindApplication
	PluginKindPayment                  = app.PluginKindPayment
	PluginKindProtocol                 = app.PluginKindProtocol
	PluginMediaConversion              = app.PluginMediaConversion
	PluginOriginOfficial               = app.PluginOriginOfficial
	PluginOriginSystem                 = app.PluginOriginSystem
	PluginOriginUploaded               = app.PluginOriginUploaded
	PluginPortraitClearance            = app.PluginPortraitClearance
	PluginPromptOptimizer              = app.PluginPromptOptimizer
	PluginScopeSystem                  = app.PluginScopeSystem
	PluginScopeUser                    = app.PluginScopeUser
	PoseLibraryFileImage               = app.PoseLibraryFileImage
	PoseLibraryFileThumb               = app.PoseLibraryFileThumb
	PoseLibraryMaxImageBytes           = app.PoseLibraryMaxImageBytes
	PoseLibraryMaxImportBytes          = app.PoseLibraryMaxImportBytes
	ReasonBadGateway                   = app.ReasonBadGateway
	ReasonConflict                     = app.ReasonConflict
	ReasonFailedPrecondition           = app.ReasonFailedPrecondition
	ReasonForbidden                    = app.ReasonForbidden
	ReasonInternal                     = app.ReasonInternal
	ReasonInvalidArgument              = app.ReasonInvalidArgument
	ReasonNotFound                     = app.ReasonNotFound
	ReasonProjectNameConflict          = app.ReasonProjectNameConflict
	ReasonQuotaExceeded                = app.ReasonQuotaExceeded
	ReasonRateLimited                  = app.ReasonRateLimited
	ReasonTimeout                      = app.ReasonTimeout
	ReasonUnauthorized                 = app.ReasonUnauthorized
	ReasonUnavailable                  = app.ReasonUnavailable
	ReasonUpstreamDNSFailed            = app.ReasonUpstreamDNSFailed
	SessionCookieName                  = app.SessionCookieName
	SkillPackageEditMaxBytes           = app.SkillPackageEditMaxBytes
	SkillPackageUploadMaxBytes         = app.SkillPackageUploadMaxBytes
	WorkbenchKindImage                 = app.WorkbenchKindImage
	WorkbenchKindVideo                 = app.WorkbenchKindVideo
	WorkflowPluginRunningHub           = app.WorkflowPluginRunningHub
)

var (
	AllowedPrivateUpstreamHost                 = app.AllowedPrivateUpstreamHost
	AppearanceAssetMaxBytes                    = app.AppearanceAssetMaxBytes
	ApplyDefaultOutboundHeaders                = app.ApplyDefaultOutboundHeaders
	ApplyOutboundHeaders                       = app.ApplyOutboundHeaders
	BadAuthRequest                             = app.BadAuthRequest
	CapabilitySpecFromModelCapabilityConfig    = app.CapabilitySpecFromModelCapabilityConfig
	ChannelAPIURL                              = app.ChannelAPIURL
	ChannelAPIURLForProtocol                   = app.ChannelAPIURLForProtocol
	ChannelSlotFailureDetails                  = app.ChannelSlotFailureDetails
	ComputePriceConfigured                     = app.ComputePriceConfigured
	ComputeTierPriceConfigured                 = app.ComputeTierPriceConfigured
	CustomRelayHTTPClient                      = app.CustomRelayHTTPClient
	DecodeCapabilitySpec                       = app.DecodeCapabilitySpec
	DecodeModelCapabilityConfig                = app.DecodeModelCapabilityConfig
	DecodeRelayOutboundHeaders                 = app.DecodeRelayOutboundHeaders
	DefaultImageCapabilityConfig               = app.DefaultImageCapabilityConfig
	DefaultModelCapabilityConfig               = app.DefaultModelCapabilityConfig
	DefaultModelCapabilityConfigForModel       = app.DefaultModelCapabilityConfigForModel
	EffectiveDefaultOutboundUserAgent          = app.EffectiveDefaultOutboundUserAgent
	EncodeOutboundHeadersJSON                  = app.EncodeOutboundHeadersJSON
	EnsureChatCompletionStreamUsageRequest     = app.EnsureChatCompletionStreamUsageRequest
	ErrNotBuiltinSkill                         = app.ErrNotBuiltinSkill
	ErrPlaybackNotReady                        = app.ErrPlaybackNotReady
	Forbidden                                  = app.Forbidden
	FormatModelError                           = app.FormatModelError
	GetModelErrorCode                          = app.GetModelErrorCode
	HasValidPrice                              = app.HasValidPrice
	InvalidModelSelection                      = app.InvalidModelSelection
	IsModelError                               = app.IsModelError
	IsProjectNotFound                          = app.IsProjectNotFound
	MatchCapability                            = app.MatchCapability
	ModelCapabilityNotSupported                = app.ModelCapabilityNotSupported
	ModelCatalogMismatch                       = app.ModelCatalogMismatch
	ModelPriceNotConfigured                    = app.ModelPriceNotConfigured
	ModelRequestIntentFromTaskInput            = app.ModelRequestIntentFromTaskInput
	ModelRouteUnavailable                      = app.ModelRouteUnavailable
	New                                        = app.New
	NewAppError                                = app.NewAppError
	NewDramaEstimateRequest                    = app.NewDramaEstimateRequest
	NewModelError                              = app.NewModelError
	NormalizeCapabilitySpec                    = app.NormalizeCapabilitySpec
	NormalizeModelCapabilityConfig             = app.NormalizeModelCapabilityConfig
	NormalizeModelCapabilityConfigForModel     = app.NormalizeModelCapabilityConfigForModel
	NormalizeOutboundHeaders                   = app.NormalizeOutboundHeaders
	NotFound                                   = app.NotFound
	OutboundHTTPClient                         = app.OutboundHTTPClient
	OutboundHTTPClientWithProxy                = app.OutboundHTTPClientWithProxy
	ParseOutboundHeadersJSON                   = app.ParseOutboundHeadersJSON
	PaymentNotificationResponseFor             = app.PaymentNotificationResponseFor
	PaymentNotificationResponseForWithRegistry = app.PaymentNotificationResponseForWithRegistry
	ProviderRequestFailed                      = app.ProviderRequestFailed
	QuotaExceeded                              = app.QuotaExceeded
	RateLimited                                = app.RateLimited
	ReasonForStatus                            = app.ReasonForStatus
	SanitizeAPICallPayload                     = app.SanitizeAPICallPayload
	SetDefaultOutboundUserAgentResolver        = app.SetDefaultOutboundUserAgentResolver
	StreamUsageOptionRejectedResponse          = app.StreamUsageOptionRejectedResponse
	SystemProxyChatCompletionPath              = app.SystemProxyChatCompletionPath
	Unauthorized                               = app.Unauthorized
	ValidateCapabilitySpec                     = app.ValidateCapabilitySpec
	ValidateChannelModelPrice                  = app.ValidateChannelModelPrice
	ValidateCustomRelayURL                     = app.ValidateCustomRelayURL
	ValidateLogicalModelPrice                  = app.ValidateLogicalModelPrice
	ValidateOutboundHost                       = app.ValidateOutboundHost
	ValidateOutboundURL                        = app.ValidateOutboundURL
	ValidatePriceTierPrice                     = app.ValidatePriceTierPrice
	ValidateProxyURL                           = app.ValidateProxyURL
	WrapAppError                               = app.WrapAppError
)

func MCPBridgeSignTicket(user *model.User, secret string, now time.Time) (string, error) {
	return app.MCPBridgeSignTicket(user, secret, now)
}

func CloudAgentCapabilitySetInfo() CloudAgentCapabilitySet {
	return app.CloudAgentCapabilitySetInfo()
}

func CloudAgentSupportedToolNames() []string {
	return app.CloudAgentSupportedToolNames()
}
