package configcenter

type AppearanceConfig struct {
	BrandName      string `json:"brandName"`
	BrandSlug      string `json:"brandSlug"`
	Tagline        string `json:"tagline"`
	LogoURL        string `json:"logoUrl"`
	FaviconURL     string `json:"faviconUrl"`
	PrimaryColor   string `json:"primaryColor"`
	SEOTitle       string `json:"seoTitle"`
	SEODescription string `json:"seoDescription"`
	DefaultTheme   string `json:"defaultTheme"` // system | light | dark
	HomepageURL    string `json:"homepageUrl"`
}

type AuthConfig struct {
	RegistrationEnabled bool `json:"registrationEnabled"`
	SessionTTLHours     int  `json:"sessionTtlHours"`
	PasswordMinLength   int  `json:"passwordMinLength"`
}

type LimitsConfig struct {
	ActiveTaskLimit  int `json:"activeTaskLimit"`
	ResourceUploadMB int `json:"resourceUploadMB"`
	StoredFileGB     int `json:"storedFileGB"`
	AvatarMaxMB      int `json:"avatarMaxMB"`
	AttachmentMaxMB  int `json:"attachmentMaxMB"`
	MaxCanvasNodes   int `json:"maxCanvasNodes"`
}

type BillingConfig struct {
	CreditsEnabled           bool    `json:"creditsEnabled"`
	Currency                 string  `json:"currency"`
	USDCNYRate               float64 `json:"usdCnyRate"`
	CreditScale              int64   `json:"creditScale"`
	SignupBonusMicrocredits  int64   `json:"signupBonusMicrocredits"`
	CheckinBonusMicrocredits int64   `json:"checkinBonusMicrocredits"`
}

type StorageConfig struct {
	Driver          string `json:"driver"` // local | s3
	Endpoint        string `json:"endpoint"`
	Region          string `json:"region"`
	Bucket          string `json:"bucket"`
	AccessKeyID     string `json:"accessKeyId"`
	SecretAccessKey string `json:"secretAccessKey"`
	PublicBaseURL   string `json:"publicBaseUrl"`
	PathPrefix      string `json:"pathPrefix"`
}

type PaginationDefaults struct {
	Default int `json:"default"`
	Assets  int `json:"assets"`
	Admin   int `json:"admin"`
}

type DefaultsConfig struct {
	AspectRatios     []string           `json:"aspectRatios"`
	ImageResolutions []string           `json:"imageResolutions"`
	VideoResolutions []string           `json:"videoResolutions"`
	Pagination       PaginationDefaults `json:"pagination"`
}

type RuntimeConfig struct {
	WorkerConcurrency  int `json:"workerConcurrency"`
	ChannelConcurrency int `json:"channelConcurrency"`
	TaskTimeoutSeconds int `json:"taskTimeoutSeconds"`
}

type Snapshot struct {
	Revision   int64            `json:"revision"`
	Appearance AppearanceConfig `json:"appearance"`
	Auth       AuthConfig       `json:"auth"`
	Features   map[string]bool  `json:"features"`
	Limits     LimitsConfig     `json:"limits"`
	Billing    BillingConfig    `json:"billing"`
	Storage    StorageConfig    `json:"storage"`
	Defaults   DefaultsConfig   `json:"defaults"`
	Runtime    RuntimeConfig    `json:"runtime"`
}

type PublicStorageInfo struct {
	Driver        string `json:"driver"`
	PublicBaseURL string `json:"publicBaseUrl"`
}

type BootstrapPayload struct {
	Revision          string            `json:"revision"`
	Appearance        AppearanceConfig  `json:"appearance"`
	OutboundUserAgent string            `json:"outboundUserAgent"`
	Auth              AuthConfig        `json:"auth"`
	Features          map[string]bool   `json:"features"`
	Limits            LimitsConfig      `json:"limits"`
	Billing           BillingConfig     `json:"billing"`
	Storage           PublicStorageInfo `json:"storage"`
	Defaults          DefaultsConfig    `json:"defaults"`
	Extensions        any               `json:"extensions"`
	Session           any               `json:"session"`
}

func defaultSnapshot(defaultHomepage string) Snapshot {
	return Snapshot{
		Revision: 1,
		Appearance: AppearanceConfig{
			BrandName:      "HuabuTV Canvas",
			BrandSlug:      "huabutv-canvas",
			Tagline:        "轻量可扩展的 AI 无限画布底座",
			PrimaryColor:   "#2563eb",
			SEOTitle:       "HuabuTV Canvas",
			SEODescription: "轻量、开源、可扩展的 AI 无限画布与应用底座",
			DefaultTheme:   "system",
			HomepageURL:    defaultHomepage,
		},
		Auth: AuthConfig{
			RegistrationEnabled: true,
			SessionTTLHours:     168,
			PasswordMinLength:   8,
		},
		Features: map[string]bool{
			"canvas":         true,
			"excalidraw":     true,
			"assets":         true,
			"tasks":          true,
			"wallet":         true,
			"extensions":     true,
			"customChannels": true,
		},
		Limits: LimitsConfig{
			ActiveTaskLimit:  5,
			ResourceUploadMB: 50,
			StoredFileGB:     10,
			AvatarMaxMB:      5,
			AttachmentMaxMB:  20,
			MaxCanvasNodes:   500,
		},
		Billing: BillingConfig{
			CreditsEnabled:           true,
			Currency:                 "CNY",
			USDCNYRate:               7.2,
			CreditScale:              1_000_000,
			SignupBonusMicrocredits:  10_000_000,
			CheckinBonusMicrocredits: 1_000_000,
		},
		Storage: StorageConfig{
			Driver:     "local",
			Region:     "auto",
			PathPrefix: "uploads",
		},
		Defaults: DefaultsConfig{
			AspectRatios:     []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"},
			ImageResolutions: []string{"1k", "2k", "4k"},
			VideoResolutions: []string{"480p", "720p", "1080p"},
			Pagination:       PaginationDefaults{Default: 20, Assets: 40, Admin: 20},
		},
		Runtime: RuntimeConfig{
			WorkerConcurrency:  4,
			ChannelConcurrency: 4,
			TaskTimeoutSeconds: 300,
		},
	}
}
