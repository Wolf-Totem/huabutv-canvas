package pluginhost

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/protocol"
)

const (
	OriginOfficial = "official"
	OriginSystem   = "system"
	OriginUploaded = "uploaded"

	KindProtocol    = "protocol"
	KindApplication = "application"
	KindPayment     = "payment"
	KindSMS         = "sms"

	ScopeSystem = "system"
	ScopeUser   = "user"

	ConfigurationNone   = "none"
	ConfigurationSystem = "system"
	ConfigurationUser   = "user"

	ManifestMaxBytes        = protocol.PluginManifestMaxBytes
	PaymentRuntimeReadyFile = ".ready"
)

// ManagementView 描述插件的宿主托管属性，由服务端统一计算，上传包不可伪造权限。
type ManagementView struct {
	Origin             string `json:"origin"`
	Kind               string `json:"kind"`
	ActivationScope    string `json:"activationScope"`
	ConfigurationScope string `json:"configurationScope"`
}

// RequestPackageVersion 记录请求协议插件的历史归档版本摘要，用于保证已绑定任务可回溯。
type RequestPackageVersion struct {
	Version string `json:"version"`
	SHA256  string `json:"sha256"`
}

// ManifestView 是返回给前端插件中心的插件清单投影。
type ManifestView struct {
	APIVersion    string                         `json:"apiVersion"`
	ID            string                         `json:"id"`
	Name          string                         `json:"name"`
	Version       string                         `json:"version"`
	Entry         string                         `json:"entry,omitempty"`
	Surfaces      []string                       `json:"surfaces,omitempty"`
	Description   string                         `json:"description,omitempty"`
	Documentation string                         `json:"documentation,omitempty"`
	Author        string                         `json:"author,omitempty"`
	Permissions   []string                       `json:"permissions"`
	Trusted       bool                           `json:"trusted"`
	UpstreamKind  string                         `json:"upstreamKind,omitempty"`
	Runtime       protocol.ManifestRuntime       `json:"runtime,omitempty"`
	Configuration protocol.ManifestConfiguration `json:"configuration,omitempty"`
	Contributes   protocol.ManifestContributions `json:"contributes"`
}

// View 是插件宿主向业务层及前端插件中心暴露的统一插件视图。
type View struct {
	Manifest    ManifestView            `json:"manifest"`
	Source      string                  `json:"source"`
	FileName    string                  `json:"fileName"`
	Package     string                  `json:"package"`
	SHA256      string                  `json:"sha256"`
	InstalledAt time.Time               `json:"installedAt"`
	UpdatedAt   time.Time               `json:"updatedAt"`
	Status      string                  `json:"status"`
	Error       string                  `json:"error,omitempty"`
	Management  ManagementView          `json:"management"`
	Releases    []RequestPackageVersion `json:"releases,omitempty"`
}

// RegistryRecord 持久化在 plugin_registry.json 中的单条插件索引记录。
type RegistryRecord struct {
	ID            string                  `json:"id"`
	Raw           json.RawMessage         `json:"manifest"`
	Source        string                  `json:"source"`
	FileName      string                  `json:"fileName,omitempty"`
	PackagePath   string                  `json:"packagePath,omitempty"`
	PackageSHA256 string                  `json:"packageSha256,omitempty"`
	InstalledAt   time.Time               `json:"installedAt"`
	UpdatedAt     time.Time               `json:"updatedAt"`
	History       []RequestPackageVersion `json:"requestReleases,omitempty"`
	Withdrawn     bool                    `json:"withdrawn,omitempty"`
}

// HashBytes 计算插件包或清单字节的 SHA-256 十六进制摘要。
func HashBytes(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

// IsSupportedPackageFileName 判断文件名是否为受支持的插件归档格式。
func IsSupportedPackageFileName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(lower, ".huabutv-plugin") || strings.HasSuffix(lower, ".yingce-plugin")
}

// IsBuiltInSource 判断插件来源是否属于内置/官方受管插件。
func IsBuiltInSource(source string) bool {
	switch strings.TrimSpace(source) {
	case "bundled", OriginOfficial, OriginSystem:
		return true
	default:
		return false
	}
}

// SelfCheckModule 将插件宿主接入统一 kernel.ModuleHost 启动自检流程。
func SelfCheckModule(initErr error, listViews func() []View) kernel.Module {
	return kernel.FuncSelfCheckModule{
		ModuleName: "plugin-host",
		Check: func(_ context.Context) kernel.SelfCheckReport {
			report := kernel.SelfCheckReport{Module: "plugin-host", OK: true}
			if initErr != nil {
				report.OK = false
				report.Issues = append(report.Issues, kernel.SelfCheckIssue{
					Module:   "plugin-host",
					Code:     "plugin_runtime_init_failed",
					Severity: kernel.SelfCheckSeverityError,
					Summary:  "插件宿主运行时初始化失败",
				})
				return report
			}
			if listViews == nil {
				return report
			}
			views := listViews()
			report.Checked = len(views)
			for _, view := range views {
				if view.Status != "" && view.Status != "active" && view.Status != "loaded" && view.Error != "" {
					report.OK = false
					report.Issues = append(report.Issues, kernel.SelfCheckIssue{
						Module:   "plugin-host",
						Code:     "plugin_load_error",
						Severity: kernel.SelfCheckSeverityWarn,
						Target:   view.Manifest.ID,
						Summary:  "插件加载存在异常，请在插件管理中检查",
					})
				}
			}
			return report
		},
	}
}
