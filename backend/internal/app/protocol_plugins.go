package app

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"huabutv/backend/internal/payment"
	"huabutv/backend/internal/pluginhost"
	"huabutv/backend/internal/protocol"
)

const (
	protocolPluginMaxBytes  = pluginhost.ManifestMaxBytes
	paymentRuntimeReadyFile = pluginhost.PaymentRuntimeReadyFile
)

// PluginView / PluginManifestView / pluginRegistryRecord / requestPackageVersion 均已收口至
// 独立底座包 backend/internal/pluginhost，app 层通过类型别名保持外部契约 100% 兼容。
type (
	PluginView            = pluginhost.View
	PluginManifestView    = pluginhost.ManifestView
	pluginRegistryRecord  = pluginhost.RegistryRecord
	requestPackageVersion = pluginhost.RequestPackageVersion
)

type pluginRecord struct {
	Raw           []byte
	Metadata      protocol.Metadata
	Source        string
	FileName      string
	PackagePath   string
	PackageSHA256 string
	SHA256        string
	InstalledAt   time.Time
	UpdatedAt     time.Time
	Status        string
	Error         string
	History       []requestPackageVersion
}

type pluginRuntime struct {
	mu              sync.RWMutex
	mutationMu      sync.Mutex
	registryPath    string
	packageDir      string
	plugins         map[string]pluginRecord
	cachedViews     []PluginView
	generation      uint64
	registry        *protocol.Registry
	paymentRegistry *payment.Registry
}

func retainRequestPackage(record pluginRegistryRecord, next protocol.Manifest, digest string) ([]requestPackageVersion, error) {
	return pluginhost.RetainRequestPackage(record, next, digest)
}

func newPluginRuntime(dataDir string) (*pluginRuntime, error) {
	dataDir = strings.TrimSpace(dataDir)
	if dataDir == "" {
		return nil, errors.New("plugin data directory is empty")
	}
	var err error
	dataDir, err = filepath.Abs(dataDir)
	if err != nil {
		return nil, fmt.Errorf("plugin data directory is invalid: %w", err)
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, fmt.Errorf("create plugin registry directory: %w", err)
	}
	packageDir := filepath.Join(dataDir, "plugin-packages")
	if err := os.MkdirAll(packageDir, 0o700); err != nil {
		return nil, fmt.Errorf("create plugin package directory: %w", err)
	}
	center := &pluginRuntime{registryPath: filepath.Join(dataDir, "plugin_registry.json"), packageDir: packageDir, plugins: make(map[string]pluginRecord)}
	if err := center.bootstrapBuiltInPlugins(); err != nil {
		return nil, err
	}
	if err := center.reload(); err != nil {
		return nil, err
	}
	return center, nil
}

func isSupportedPluginPackageFileName(name string) bool {
	return pluginhost.IsSupportedPackageFileName(name)
}

func (c *pluginRuntime) bootstrapBuiltInPlugins() error {
	stored, err := c.readRegistry()
	if err != nil {
		return err
	}
	byID := make(map[string]pluginRegistryRecord, len(stored))
	for _, record := range stored {
		byID[record.ID] = record
	}
	officialDir, err := officialPluginPackageDir()
	if err != nil {
		return err
	}
	entries, err := os.ReadDir(officialDir)
	if err != nil {
		return fmt.Errorf("读取官方插件目录失败：%w", err)
	}
	builtInIDs := make(map[string]struct{}, len(entries)+2)
	for _, entry := range entries {
		if entry.IsDir() || !isSupportedPluginPackageFileName(entry.Name()) {
			continue
		}
		official, err := inspectOfficialPluginPackage(filepath.Join(officialDir, entry.Name()))
		if err != nil {
			return fmt.Errorf("校验官方插件包 %s：%w", entry.Name(), err)
		}
		pkg := official.info
		if strings.HasPrefix(strings.TrimSpace(pkg.Manifest.Runtime.Backend), "host:") {
			return fmt.Errorf("官方插件 %q 不能依赖 host 执行器", pkg.Manifest.Metadata.ID)
		}
		if len(pkg.Manifest.Contributes.PaymentProviders) == 0 {
			if _, err := protocol.LoadInstalledProviders(pkg.ManifestRaw, nil); err != nil {
				return fmt.Errorf("加载官方插件 %q：%w", pkg.Manifest.Metadata.ID, err)
			}
		}
		id := pkg.Manifest.Metadata.ID
		if _, duplicate := builtInIDs[id]; duplicate {
			return fmt.Errorf("官方插件 ID %q 重复", id)
		}
		builtInIDs[id] = struct{}{}
		manifest := pkg.Manifest
		record := byID[id]
		if len(record.Raw) > 0 {
			var previous protocol.Manifest
			if err := json.Unmarshal(record.Raw, &previous); err == nil {
				manifest.Metadata.Enabled = previous.Metadata.Enabled
			}
		}
		manifestData, err := json.Marshal(manifest)
		if err != nil {
			return fmt.Errorf("编码官方插件 %q：%w", id, err)
		}
		hash := official.hash
		record.History, err = retainRequestPackage(record, manifest, hash)
		if err != nil {
			return err
		}
		record.Withdrawn = false
		packageName := hash + ".yingce-plugin"
		if err := cachePluginPackage(filepath.Join(c.packageDir, packageName), official); err != nil {
			return fmt.Errorf("缓存官方插件 %q：%w", id, err)
		}
		now := time.Now().UTC()
		if record.InstalledAt.IsZero() {
			record.InstalledAt = now
		}
		source := PluginOriginOfficial
		if _, systemPayment := systemPaymentPolicies[id]; systemPayment {
			source = PluginOriginSystem
		}
		record.ID, record.Raw, record.Source, record.FileName = id, manifestData, source, entry.Name()
		record.PackagePath, record.PackageSHA256, record.UpdatedAt = packageName, hash, now
		byID[id] = record
	}
	bundledManifests := append(bundledWorkflowPluginManifests(), bundledPaymentPluginManifests()...)
	bundledManifests = append(bundledManifests, bundledSMSPluginManifests()...)
	for _, bundled := range bundledManifests {
		builtInIDs[bundled.Metadata.ID] = struct{}{}
		if existing, exists := byID[bundled.Metadata.ID]; exists && existing.PackagePath != "" && isSystemPaymentPluginID(bundled.Metadata.ID) {
			// An official package is the executable source of truth. The bundled
			// manifest remains only as a fallback when the package is unavailable.
			continue
		}
		data, err := json.Marshal(bundled)
		if err != nil {
			return fmt.Errorf("encode built-in plugin %s: %w", bundled.Metadata.ID, err)
		}
		record := byID[bundled.Metadata.ID]
		if len(record.Raw) > 0 {
			var installed protocol.Manifest
			if err := json.Unmarshal(record.Raw, &installed); err != nil {
				return fmt.Errorf("decode built-in plugin %s: %w", bundled.Metadata.ID, err)
			}
			bundled.Metadata.Enabled = installed.Metadata.Enabled
			data, err = json.Marshal(bundled)
			if err != nil {
				return fmt.Errorf("encode built-in plugin %s: %w", bundled.Metadata.ID, err)
			}
		}
		now := time.Now().UTC()
		if record.InstalledAt.IsZero() {
			record.InstalledAt = now
		}
		source := PluginOriginOfficial
		if _, systemPayment := systemPaymentPolicies[bundled.Metadata.ID]; systemPayment {
			source = PluginOriginSystem
		}
		if isSystemSMSPluginID(bundled.Metadata.ID) {
			source = PluginOriginSystem
		}
		record.UpdatedAt = now
		record.ID, record.Raw, record.Source, record.PackagePath = bundled.Metadata.ID, data, source, ""
		byID[bundled.Metadata.ID] = record
	}
	result := make([]pluginRegistryRecord, 0, len(byID))
	for _, record := range byID {
		if isBuiltInPluginSource(record.Source) {
			if _, exists := builtInIDs[record.ID]; !exists {
				// Built-in records are reconciled from repository packages and host
				// manifests on every startup, so removed plugins cannot survive stale.
				var manifest protocol.Manifest
				if err := json.Unmarshal(record.Raw, &manifest); err != nil {
					return err
				}
				if record.PackageSHA256 == "" || len(manifest.Contributes.Providers) == 0 {
					continue
				}
				record.Withdrawn = true
			}
		}
		result = append(result, record)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return c.writeRegistry(result)
}

// 检查结果只携带清单和源文件身份，整包字节在本次校验后即可回收。
type officialPluginPackage struct {
	path   string
	source os.FileInfo
	hash   string
	info   protocol.PluginPackageInfo
}

type officialPluginPackageMetadata struct {
	source   os.FileInfo
	hash     string
	manifest string
}

// 重复构造 Service 仍复用包校验结果；每个路径只保留最新的小型元数据，
// 不为测试提速在生产中常驻所有平台的支付 ZIP。锁也避免并发冷启动重复读入大包。
var officialPluginPackageCache = struct {
	sync.Mutex
	entries map[string]officialPluginPackageMetadata
}{entries: make(map[string]officialPluginPackageMetadata)}

func inspectOfficialPluginPackage(path string) (officialPluginPackage, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return officialPluginPackage{}, err
	}
	officialPluginPackageCache.Lock()
	defer officialPluginPackageCache.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		delete(officialPluginPackageCache.entries, path)
		return officialPluginPackage{}, err
	}
	cached, ok := officialPluginPackageCache.entries[path]
	if !ok || !sameOfficialPluginFile(cached.source, info) {
		delete(officialPluginPackageCache.entries, path)
		if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > protocol.PluginPackageMaxBytes {
			return officialPluginPackage{}, errors.New("官方插件包不是有效大小的普通文件")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return officialPluginPackage{}, err
		}
		// 只解压清单，保留协议包的完整结构校验；执行时仍校验摘要并解压本机平台。
		pkg, err := protocol.InspectPluginPackage(data)
		if err != nil {
			return officialPluginPackage{}, err
		}
		after, err := os.Stat(path)
		if err != nil {
			return officialPluginPackage{}, err
		}
		if !sameOfficialPluginFile(info, after) || int64(len(data)) != info.Size() {
			return officialPluginPackage{}, errors.New("官方插件包在校验期间发生变化")
		}
		cached = officialPluginPackageMetadata{source: info, hash: pluginHash(data), manifest: string(pkg.ManifestRaw)}
		officialPluginPackageCache.entries[path] = cached
	}
	// 冷、热路径均独立解码，也不把缓存的原始清单切片暴露给调用方。
	raw := []byte(cached.manifest)
	var manifest protocol.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return officialPluginPackage{}, err
	}
	return officialPluginPackage{path: path, source: cached.source, hash: cached.hash, info: protocol.PluginPackageInfo{Manifest: manifest, ManifestRaw: raw}}, nil
}

func sameOfficialPluginFile(left, right os.FileInfo) bool {
	return left != nil && right != nil && os.SameFile(left, right) && left.Size() == right.Size() && left.ModTime().Equal(right.ModTime())
}

func isSystemPaymentPluginID(id string) bool {
	_, ok := systemPaymentPolicies[strings.TrimSpace(id)]
	return ok
}

func isBuiltInPluginSource(source string) bool {
	return pluginhost.IsBuiltInSource(source)
}

func officialPluginPackageDir() (string, error) {
	return pluginhost.OfficialPackageDir()
}

func (c *pluginRuntime) reload() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	stored, err := c.readRegistry()
	if err != nil {
		return err
	}
	plugins := make(map[string]pluginRecord)
	registry, err := protocol.NewRegistry()
	if err != nil {
		return err
	}
	for _, storedRecord := range stored {
		data := storedRecord.Raw
		if len(data) > protocolPluginMaxBytes {
			return fmt.Errorf("plugin %s exceeds %d bytes", storedRecord.ID, protocolPluginMaxBytes)
		}
		var manifest protocol.Manifest
		if err := json.Unmarshal(data, &manifest); err != nil {
			return fmt.Errorf("decode plugin %s: %w", storedRecord.ID, err)
		}
		metadata := manifest.Metadata
		if strings.TrimSpace(metadata.ID) == "" {
			return fmt.Errorf("plugin %s has no metadata id", storedRecord.ID)
		}
		if _, exists := plugins[metadata.ID]; exists {
			return fmt.Errorf("duplicate installed protocol %q", metadata.ID)
		}
		packageSHA256 := storedRecord.PackageSHA256
		if packageSHA256 == "" && strings.TrimSpace(storedRecord.PackagePath) == "" {
			packageSHA256 = pluginHash(data)
		}
		if storedRecord.PackagePath != "" && len(manifest.Contributes.Providers) > 0 {
			current := requestPackageVersion{Version: metadata.Version, SHA256: packageSHA256}
			for _, release := range append([]requestPackageVersion{current}, storedRecord.History...) {
				verified, err := c.verifiedRequestManifest(metadata.ID, release, metadata.Enabled)
				if err != nil {
					return err
				}
				raw, err := json.Marshal(verified)
				if err != nil {
					return err
				}
				if release == current {
					data = raw
				}
				adapters, err := protocol.LoadInstalledProviders(raw, nil)
				if err != nil {
					return err
				}
				if err := registry.RegisterRelease(metadata.ID, release.Version, release.SHA256, release == current, metadata.Enabled && !storedRecord.Withdrawn, adapters, verified.Contributes.Workflows); err != nil {
					return err
				}
			}
		}
		if !storedRecord.Withdrawn {
			plugins[metadata.ID] = pluginRecord{Raw: data, Metadata: metadata, Source: storedRecord.Source, FileName: storedRecord.FileName, PackagePath: storedRecord.PackagePath, PackageSHA256: packageSHA256, SHA256: packageSHA256, InstalledAt: storedRecord.InstalledAt, UpdatedAt: storedRecord.UpdatedAt, Status: "invalid", History: storedRecord.History}
		}
	}
	for id, record := range plugins {
		var manifest protocol.Manifest
		if err := json.Unmarshal(record.Raw, &manifest); err != nil {
			record.Error = err.Error()
			plugins[id] = record
			continue
		}
		if len(manifest.Contributes.PaymentProviders) > 0 && record.Source == PluginOriginUploaded {
			backend := strings.TrimSpace(manifest.Runtime.Backend)
			if strings.HasPrefix(backend, "host:") {
				record.Metadata.Enabled = false
				record.Status = "invalid"
				record.Error = "首期支付插件只能使用系统宿主适配器"
				plugins[id] = record
				continue
			}
			if backend != "rpc" && backend != "wasm" {
				record.Metadata.Enabled = false
				record.Status = "invalid"
				record.Error = "上传支付插件必须声明 rpc 或 wasm 后端"
				plugins[id] = record
				continue
			}
		}
		if len(manifest.Contributes.SMSProviders) > 0 && (record.Source == PluginOriginUploaded || !isSystemSMSPluginID(id)) {
			record.Metadata.Enabled, record.Status, record.Error = false, "invalid", "短信插件仅支持系统宿主适配器"
			plugins[id] = record
			continue
		}
		if (len(manifest.Contributes.PaymentProviders) > 0 || len(manifest.Contributes.SMSProviders) > 0) && len(manifest.Contributes.Providers) == 0 {
			if record.Metadata.Enabled {
				record.Status = "enabled"
			} else {
				record.Status = "disabled"
			}
			plugins[id] = record
			continue
		}
		adapters, loadErr := protocol.LoadInstalledProviders(record.Raw, nil)
		if loadErr != nil {
			record.Metadata.Enabled = false
			record.Metadata.UnavailableReason = loadErr.Error()
			record.Error = loadErr.Error()
			_ = registry.Register(protocol.UnavailableAdapter{Info: record.Metadata})
			plugins[id] = record
			continue
		}
		if !record.Metadata.Enabled {
			record.Status = "disabled"
			for _, adapter := range adapters {
				info := adapter.Metadata()
				info.Enabled = false
				_ = registry.Register(protocol.UnavailableAdapter{Info: info})
			}
			plugins[id] = record
			continue
		}
		registrationFailed := false
		for _, adapter := range adapters {
			if err := registry.Register(adapter); err != nil {
				record.Error = err.Error()
				registrationFailed = true
			}
		}
		if registrationFailed {
			plugins[id] = record
			continue
		}
		record.Status = "enabled"
		plugins[id] = record
	}
	c.plugins = plugins
	c.registry = registry
	// Payment adapters are loaded exclusively from validated plugin packages.
	// An empty registry is intentional when the official package is unavailable;
	// payment writes must fail closed instead of silently using host code.
	basePayment, registryErr := payment.NewRegistry()
	if registryErr != nil {
		return registryErr
	}
	dynamicPayments := make([]payment.Provider, 0)
	for id, record := range plugins {
		if (record.Source != PluginOriginUploaded && record.Source != PluginOriginOfficial && record.Source != PluginOriginSystem) || !record.Metadata.Enabled || record.Status != "enabled" {
			continue
		}
		var manifest protocol.Manifest
		if err := json.Unmarshal(record.Raw, &manifest); err != nil || len(manifest.Contributes.PaymentProviders) == 0 {
			continue
		}
		if strings.TrimSpace(manifest.Runtime.Backend) != "rpc" {
			record.Status = "invalid"
			record.Error = "wasm 支付运行时尚未启用"
			plugins[id] = record
			continue
		}
		packageData, readErr := os.ReadFile(filepath.Join(c.packageDir, filepath.Base(record.PackagePath)))
		if readErr != nil {
			record.Status = "invalid"
			record.Error = "支付插件包文件不存在"
			plugins[id] = record
			continue
		}
		packageSHA256 := pluginHash(packageData)
		if expected := strings.TrimSpace(record.PackageSHA256); expected != "" && !strings.EqualFold(expected, packageSHA256) {
			record.Status = "invalid"
			record.Error = "支付插件包完整性校验失败"
			plugins[id] = record
			continue
		}
		record.PackageSHA256 = packageSHA256
		record.SHA256 = packageSHA256
		plugins[id] = record
		runtimeDir, materializeErr := materializePaymentBackendFromPackage(c.packageDir, packageSHA256, manifest.Runtime.BackendEntry, packageData)
		if materializeErr != nil {
			record.Status = "invalid"
			record.Error = materializeErr.Error()
			plugins[id] = record
			continue
		}
		for _, contribution := range manifest.Contributes.PaymentProviders {
			provider, providerErr := payment.NewRPCProvider(payment.DescriptorFromManifest(manifest, contribution), runtimeDir, manifest.Runtime.BackendEntry)
			if providerErr != nil {
				record.Status = "invalid"
				record.Error = providerErr.Error()
				continue
			}
			dynamicPayments = append(dynamicPayments, provider)
		}
	}
	dynamicIDs := make(map[string]struct{}, len(dynamicPayments))
	for _, provider := range dynamicPayments {
		dynamicIDs[provider.Descriptor().ID] = struct{}{}
	}
	baseProviders := make([]payment.Provider, 0)
	for _, provider := range basePayment.Providers() {
		if _, replaced := dynamicIDs[provider.Descriptor().ID]; !replaced {
			baseProviders = append(baseProviders, provider)
		}
	}
	providers := append(baseProviders, dynamicPayments...)
	c.paymentRegistry, err = payment.NewRegistry(providers...)
	if err != nil {
		return err
	}
	c.plugins = plugins
	views := make([]PluginView, 0, len(plugins))
	for _, item := range plugins {
		views = append(views, item.view())
	}
	sort.Slice(views, func(i, j int) bool { return views[i].Manifest.ID < views[j].Manifest.ID })
	c.cachedViews = views
	c.generation++
	return nil
}

func materializePaymentBackendFromPackage(packageDir, hash, backendEntry string, packageData []byte) (string, error) {
	return pluginhost.MaterializePaymentBackendFromPackage(packageDir, hash, backendEntry, packageData)
}

func materializePaymentBackend(packageDir, hash string, pkg protocol.PluginPackage) (string, error) {
	return pluginhost.MaterializePaymentBackend(packageDir, hash, pkg)
}

func paymentRuntimeReady(root, digest, backendEntry string) bool {
	return pluginhost.PaymentRuntimeReady(root, digest, backendEntry)
}

func (c *pluginRuntime) snapshotViews() ([]PluginView, uint64) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if c.cachedViews != nil {
		return c.cachedViews, c.generation
	}
	items := make([]PluginView, 0, len(c.plugins))
	for _, item := range c.plugins {
		items = append(items, item.view())
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Manifest.ID < items[j].Manifest.ID })
	return items, c.generation
}

func (c *pluginRuntime) list() []PluginView {
	views, _ := c.snapshotViews()
	return clonePluginViews(views)
}

func (item pluginRecord) view() PluginView {
	view := PluginView{Manifest: pluginManifestView(item.Raw, item.Metadata, item.Source), Source: item.Source, FileName: item.FileName, Package: protocol.PluginPackageFormat, SHA256: item.SHA256, InstalledAt: item.InstalledAt, UpdatedAt: item.UpdatedAt, Status: item.Status, Error: item.Error}
	if item.PackagePath != "" && len(view.Manifest.Contributes.Providers) > 0 {
		view.Releases = append([]requestPackageVersion{{Version: item.Metadata.Version, SHA256: item.SHA256}}, item.History...)
	}
	return view
}

func (c *pluginRuntime) registrySnapshot() *protocol.Registry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.registry
}

func (c *pluginRuntime) verifiedRequestManifest(id string, release requestPackageVersion, enabled bool) (*protocol.Manifest, error) {
	return pluginhost.ReadVerifiedRequestManifest(c.packageDir, id, release, enabled)
}

func (c *pluginRuntime) paymentRegistrySnapshot() *payment.Registry {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.paymentRegistry
}

type pluginInstallResult struct {
	PluginView
	changed bool
}

func (c *pluginRuntime) install(data []byte, fileName string, checks ...func(protocol.Manifest) error) (pluginInstallResult, error) {
	c.mutationMu.Lock()
	defer c.mutationMu.Unlock()
	return c.installLocked(data, fileName, checks...)
}

func (c *pluginRuntime) installLocked(data []byte, fileName string, checks ...func(protocol.Manifest) error) (pluginInstallResult, error) {
	if len(data) == 0 {
		return pluginInstallResult{}, BadAuthRequest("上传的插件包为空，请选择完整的 .yingce-plugin 文件。")
	}
	if len(data) > protocol.PluginPackageMaxBytes {
		return pluginInstallResult{}, BadAuthRequest("上传的插件包超过大小限制。")
	}
	pkg, err := protocol.ParsePluginPackage(data)
	if err != nil {
		if errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrAlgorithm) {
			return pluginInstallResult{}, WrapAppError(CodeInvalidArgument, "无法读取插件 ZIP 包，请重新选择完整的 .yingce-plugin 文件。", err)
		}
		return pluginInstallResult{}, WrapAppError(CodeInvalidArgument, "插件包校验失败，请检查根目录的 manifest.json 和所需文件。若使用 videoReferences，请确认当前画布后端支持该参考图布局。", err)
	}
	manifest := pkg.Manifest
	if strings.HasPrefix(strings.TrimSpace(manifest.Runtime.Backend), "host:") {
		return pluginInstallResult{}, BadAuthRequest("上传插件不能使用宿主内置执行器")
	}
	if len(manifest.Contributes.PaymentProviders) == 0 {
		if _, err := protocol.LoadInstalledProviders(pkg.ManifestRaw, nil); err != nil {
			return pluginInstallResult{}, WrapAppError(CodeInvalidArgument, "插件声明的请求协议无法加载，请检查 manifest.json 与后端版本。", err)
		}
	}
	c.mu.RLock()
	existing, exists := c.plugins[manifest.Metadata.ID]
	c.mu.RUnlock()
	hash := pluginHash(data)
	if exists && len(manifest.Contributes.Providers) != 0 && existing.Metadata.Version == manifest.Metadata.Version {
		if existing.PackageSHA256 != hash {
			return pluginInstallResult{}, NewAppError(CodeConflict, "该版本的请求插件已安装，但包摘要不同。请发布新版本。")
		}
		return pluginInstallResult{PluginView: existing.view()}, nil
	}
	if exists {
		if err := checkBuiltInPluginReplacement(existing.Source, existing.Raw, manifest); err != nil {
			return pluginInstallResult{}, err
		}
	}
	for _, check := range checks {
		if err := check(manifest); err != nil {
			return pluginInstallResult{}, err
		}
	}
	manifest.Metadata.Enabled = !exists || existing.Metadata.Enabled
	manifestData, err := json.Marshal(manifest)
	if err != nil {
		return pluginInstallResult{}, err
	}
	packageName := filepath.Base(strings.TrimSpace(fileName))
	if packageName == "." || packageName == "" || packageName == string(filepath.Separator) {
		packageName = manifest.Metadata.ID + ".yingce-plugin"
	}
	packagePath := filepath.Join(c.packageDir, hash+".yingce-plugin")
	stored, err := c.readRegistry()
	if err != nil {
		return pluginInstallResult{}, err
	}
	previousStored := append([]pluginRegistryRecord(nil), stored...)
	now := time.Now().UTC()
	newRecord := pluginRegistryRecord{ID: manifest.Metadata.ID, Raw: manifestData, Source: "uploaded", FileName: packageName, PackagePath: filepath.Base(packagePath), PackageSHA256: hash, InstalledAt: now, UpdatedAt: now}
	replaced := false
	for index, old := range stored {
		if old.ID != newRecord.ID {
			continue
		}
		if err := checkBuiltInPluginReplacement(old.Source, old.Raw, manifest); err != nil {
			return pluginInstallResult{}, err
		}
		if !old.Withdrawn && exists {
			for _, release := range existing.History {
				if release.Version == manifest.Metadata.Version && release.SHA256 == hash {
					return pluginInstallResult{PluginView: existing.view()}, nil
				}
			}
		}
		newRecord.History, err = retainRequestPackage(old, manifest, hash)
		if err != nil {
			return pluginInstallResult{}, err
		}
		newRecord.InstalledAt = old.InstalledAt
		stored[index], replaced = newRecord, true
		break
	}
	if !replaced {
		stored = append(stored, newRecord)
	}
	if err := writePluginFile(packagePath, data); err != nil {
		return pluginInstallResult{}, fmt.Errorf("保存插件包失败：%w", err)
	}
	if err := c.writeRegistry(stored); err != nil {
		return pluginInstallResult{}, fmt.Errorf("保存插件失败：%w", err)
	}
	if err := c.reload(); err != nil {
		_ = c.writeRegistry(previousStored)
		_ = c.reload()
		return pluginInstallResult{}, err
	}
	if len(newRecord.History) == 0 && exists && existing.PackagePath != "" && existing.PackagePath != filepath.Base(packagePath) {
		_ = os.Remove(filepath.Join(c.packageDir, filepath.Base(existing.PackagePath)))
	}
	for _, item := range c.list() {
		if item.Manifest.ID == manifest.Metadata.ID {
			return pluginInstallResult{PluginView: item, changed: true}, nil
		}
	}
	return pluginInstallResult{}, errors.New("插件保存后未加载")
}

func isPaymentPluginManifest(manifest protocol.Manifest) bool {
	backend := strings.TrimSpace(manifest.Runtime.Backend)
	return len(manifest.Contributes.PaymentProviders) > 0 && (backend == "rpc" || backend == "wasm")
}

func checkBuiltInPluginReplacement(source string, previousRaw []byte, next protocol.Manifest) error {
	if !isBuiltInPluginSource(source) {
		return nil
	}
	if isPaymentPluginManifest(next) {
		var previous protocol.Manifest
		if err := json.Unmarshal(previousRaw, &previous); err != nil {
			return err
		}
		if len(previous.Contributes.PaymentProviders) > 0 {
			return nil
		}
	}
	return NewAppError(CodeConflict, "内置插件不能通过上传覆盖，请随画布版本更新。")
}

func (c *pluginRuntime) setEnabled(id string, enabled bool) (PluginView, error) {
	c.mutationMu.Lock()
	defer c.mutationMu.Unlock()
	c.mu.RLock()
	record, ok := c.plugins[strings.TrimSpace(id)]
	c.mu.RUnlock()
	if !ok {
		return PluginView{}, fmt.Errorf("插件 %q 不存在", id)
	}
	var manifest protocol.Manifest
	if err := json.Unmarshal(record.Raw, &manifest); err != nil {
		return PluginView{}, err
	}
	manifest.Metadata.Enabled = enabled
	data, err := json.Marshal(manifest)
	if err != nil {
		return PluginView{}, err
	}
	stored, err := c.readRegistry()
	if err != nil {
		return PluginView{}, err
	}
	for index := range stored {
		if stored[index].ID == record.Metadata.ID {
			stored[index].Raw = data
			stored[index].UpdatedAt = time.Now().UTC()
		}
	}
	if err := c.writeRegistry(stored); err != nil {
		return PluginView{}, err
	}
	if err := c.reload(); err != nil {
		return PluginView{}, err
	}
	for _, item := range c.list() {
		if item.Manifest.ID == manifest.Metadata.ID {
			return item, nil
		}
	}
	return PluginView{}, errors.New("插件状态更新后未加载")
}

func pluginManifestView(raw []byte, metadata protocol.Metadata, source string) PluginManifestView {
	var manifest protocol.Manifest
	_ = json.Unmarshal(raw, &manifest)
	if manifest.Metadata.ID == "" {
		manifest.Metadata = metadata
	}
	permissions := manifest.Permissions
	if permissions == nil {
		permissions = []string{}
	}
	for index := range manifest.Contributes.Providers {
		if manifest.Contributes.Providers[index].Capabilities == nil {
			manifest.Contributes.Providers[index].Capabilities = []protocol.Capability{}
		}
		if manifest.Contributes.Providers[index].Scopes == nil {
			manifest.Contributes.Providers[index].Scopes = []protocol.Surface{}
		}
	}
	var upstreamKind string
	if len(manifest.Contributes.Providers) > 0 {
		upstreamKind = protocolUpstreamKind(metadata.ID, source)
	}
	return PluginManifestView{
		ID: metadata.ID, Name: metadata.Name, Version: metadata.Version, APIVersion: manifest.APIVersion, Entry: manifest.Entry, Surfaces: manifest.Surfaces,
		Description: metadata.Description, Documentation: metadata.Documentation, Author: metadata.Vendor,
		Permissions: permissions, Trusted: isBuiltInPluginSource(source), Runtime: manifest.Runtime,
		Configuration: manifest.Configuration, Contributes: manifest.Contributes, UpstreamKind: upstreamKind,
	}
}

func (c *pluginRuntime) uninstall(id string) error {
	c.mutationMu.Lock()
	defer c.mutationMu.Unlock()
	c.mu.RLock()
	record, ok := c.plugins[strings.TrimSpace(id)]
	c.mu.RUnlock()
	if !ok {
		return fmt.Errorf("插件 %q 不存在", id)
	}
	if isBuiltInPluginSource(record.Source) {
		return fmt.Errorf("内置插件 %q 不能卸载，可停用该插件", id)
	}
	stored, err := c.readRegistry()
	if err != nil {
		return err
	}
	filtered := stored[:0]
	retained := false
	for _, item := range stored {
		if item.ID == record.Metadata.ID {
			var manifest protocol.Manifest
			if err := json.Unmarshal(item.Raw, &manifest); err != nil {
				return err
			}
			if len(manifest.Contributes.Providers) > 0 && item.PackagePath != "" {
				item.Withdrawn, retained = true, true
				filtered = append(filtered, item)
			}
		} else {
			filtered = append(filtered, item)
		}
	}
	if err := c.writeRegistry(filtered); err != nil {
		return err
	}
	if err := c.reload(); err != nil {
		return err
	}
	if !retained && record.PackagePath != "" {
		_ = os.Remove(filepath.Join(c.packageDir, filepath.Base(record.PackagePath)))
	}
	return nil
}

func (c *pluginRuntime) readRegistry() ([]pluginRegistryRecord, error) {
	return pluginhost.ReadRegistry(c.registryPath)
}

func (c *pluginRuntime) writeRegistry(records []pluginRegistryRecord) error {
	return pluginhost.WriteRegistry(c.registryPath, records)
}

// 官方包随镜像不可变发布。已存在的摘要文件和同文件系统硬链接继续复用，
// 跨文件系统则流式复制并校验摘要后原子发布，不需要把整包再次读入内存。
func cachePluginPackage(path string, official officialPluginPackage) error {
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() && info.Size() == official.source.Size() {
		return nil
	}
	source, err := os.Open(official.path)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !sameOfficialPluginFile(official.source, info) {
		return errors.New("官方插件包在缓存落盘前发生变化")
	}
	if os.Link(official.path, path) == nil {
		linked, err := os.Stat(path)
		if err == nil && sameOfficialPluginFile(official.source, linked) {
			return nil
		}
		if removeErr := os.Remove(path); removeErr != nil {
			return fmt.Errorf("清理变化的官方插件包缓存失败：%w", removeErr)
		}
		return errors.New("官方插件包在缓存链接期间发生变化")
	}
	temporary, err := os.CreateTemp(filepath.Dir(path), ".plugin-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	defer temporary.Close()
	if err := temporary.Chmod(0o600); err != nil {
		return err
	}
	digest := sha256.New()
	written, err := io.Copy(io.MultiWriter(temporary, digest), io.LimitReader(source, official.source.Size()+1))
	if err != nil {
		return err
	}
	if written != official.source.Size() || hex.EncodeToString(digest.Sum(nil)) != official.hash {
		return errors.New("官方插件包缓存完整性校验失败")
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}

func writePluginFile(path string, data []byte) error {
	return pluginhost.WriteFileAtomic(path, data)
}

func pluginSource(metadata protocol.Metadata) string {
	return pluginhost.OriginUploaded
}

func pluginHash(data []byte) string {
	return pluginhost.HashBytes(data)
}
