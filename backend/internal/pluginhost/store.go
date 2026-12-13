package pluginhost

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/protocol"
)

// OfficialPackage 描述经过清单校验后的官方内置插件包元数据，避免常驻整包字节。
type OfficialPackage struct {
	Path   string
	Source os.FileInfo
	Hash   string
	Info   protocol.PluginPackageInfo
}

type officialPackageMetadata struct {
	source   os.FileInfo
	hash     string
	manifest string
}

var officialPackageCache = struct {
	sync.Mutex
	entries map[string]officialPackageMetadata
}{entries: make(map[string]officialPackageMetadata)}

// OfficialPackageDir 定位内置官方 plugin-packages 目录。
func OfficialPackageDir() (string, error) {
	if configured := strings.TrimSpace(os.Getenv("CANVAS_OFFICIAL_PLUGIN_DIR")); configured != "" {
		info, err := os.Stat(configured)
		if err != nil || !info.IsDir() {
			return "", fmt.Errorf("CANVAS_OFFICIAL_PLUGIN_DIR 不是可读目录：%s", configured)
		}
		return configured, nil
	}
	workingDir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	candidates := []string{"/app/plugin-packages"}
	current := workingDir
	for range 8 {
		candidates = append(candidates, filepath.Join(current, "plugin-packages"))
		parent := filepath.Dir(current)
		if parent == current {
			break
		}
		current = parent
	}
	for _, candidate := range candidates {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return "", errors.New("未找到官方 plugin-packages 目录；请设置 CANVAS_OFFICIAL_PLUGIN_DIR")
}

// InspectOfficialPackage 校验官方插件包结构并缓存轻量清单元数据。
func InspectOfficialPackage(path string) (OfficialPackage, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return OfficialPackage{}, err
	}
	officialPackageCache.Lock()
	defer officialPackageCache.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		delete(officialPackageCache.entries, path)
		return OfficialPackage{}, err
	}
	cached, ok := officialPackageCache.entries[path]
	if !ok || !sameOfficialFile(cached.source, info) {
		delete(officialPackageCache.entries, path)
		if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > protocol.PluginPackageMaxBytes {
			return OfficialPackage{}, errors.New("官方插件包不是有效大小的普通文件")
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return OfficialPackage{}, err
		}
		pkg, err := protocol.InspectPluginPackage(data)
		if err != nil {
			return OfficialPackage{}, err
		}
		after, err := os.Stat(path)
		if err != nil {
			return OfficialPackage{}, err
		}
		if !sameOfficialFile(info, after) || int64(len(data)) != info.Size() {
			return OfficialPackage{}, errors.New("官方插件包在校验期间发生变化")
		}
		cached = officialPackageMetadata{source: info, hash: HashBytes(data), manifest: string(pkg.ManifestRaw)}
		officialPackageCache.entries[path] = cached
	}
	raw := []byte(cached.manifest)
	var manifest protocol.Manifest
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return OfficialPackage{}, err
	}
	return OfficialPackage{
		Path:   path,
		Source: cached.source,
		Hash:   cached.hash,
		Info:   protocol.PluginPackageInfo{Manifest: manifest, ManifestRaw: raw},
	}, nil
}

func sameOfficialFile(left, right os.FileInfo) bool {
	return left != nil && right != nil && os.SameFile(left, right) && left.Size() == right.Size() && left.ModTime().Equal(right.ModTime())
}

// CacheOfficialPackage 把官方包硬链接或流式校验复制到本地插件缓存目录。
func CacheOfficialPackage(targetPath string, official OfficialPackage) error {
	if info, err := os.Stat(targetPath); err == nil && info.Mode().IsRegular() && info.Size() == official.Source.Size() {
		return nil
	}
	source, err := os.Open(official.Path)
	if err != nil {
		return err
	}
	defer source.Close()
	info, err := source.Stat()
	if err != nil {
		return err
	}
	if !sameOfficialFile(official.Source, info) {
		return errors.New("官方插件包在缓存落盘前发生变化")
	}
	if os.Link(official.Path, targetPath) == nil {
		linked, err := os.Stat(targetPath)
		if err == nil && sameOfficialFile(official.Source, linked) {
			return nil
		}
		if removeErr := os.Remove(targetPath); removeErr != nil {
			return fmt.Errorf("清理变化的官方插件包缓存失败：%w", removeErr)
		}
		return errors.New("官方插件包在缓存链接期间发生变化")
	}
	temporary, err := os.CreateTemp(filepath.Dir(targetPath), ".plugin-*.tmp")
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
	written, err := io.Copy(io.MultiWriter(temporary, digest), io.LimitReader(source, official.Source.Size()+1))
	if err != nil {
		return err
	}
	if written != official.Source.Size() || hex.EncodeToString(digest.Sum(nil)) != official.Hash {
		return errors.New("官方插件包缓存完整性校验失败")
	}
	if err := temporary.Sync(); err != nil {
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, targetPath)
}

// RetainRequestPackage 维护请求协议插件的版本归档，阻止同版本不同摘要覆写。
func RetainRequestPackage(record RegistryRecord, next protocol.Manifest, digest string) ([]RequestPackageVersion, error) {
	history := append([]RequestPackageVersion(nil), record.History...)
	if record.PackageSHA256 == "" || record.PackagePath == "" {
		return history, nil
	}
	var previous protocol.Manifest
	if err := json.Unmarshal(record.Raw, &previous); err != nil {
		return nil, err
	}
	if len(previous.Contributes.Providers) == 0 {
		return history, nil
	}
	if len(next.Contributes.Providers) == 0 {
		return nil, kernel.NewAppError(kernel.CodeConflict, "已安装请求插件的新版本必须继续提供请求协议。")
	}
	if previous.Metadata.Version != next.Metadata.Version {
		history = append(history, RequestPackageVersion{Version: previous.Metadata.Version, SHA256: record.PackageSHA256})
	} else if record.PackageSHA256 != digest {
		return nil, kernel.NewAppError(kernel.CodeConflict, "该版本的请求插件已安装，但包摘要不同。请发布新版本。")
	}
	for index, release := range history {
		if release.Version != next.Metadata.Version {
			continue
		}
		if release.SHA256 != digest {
			return nil, kernel.NewAppError(kernel.CodeConflict, "该版本的请求插件已安装，但包摘要不同。请发布新版本。")
		}
		return append(history[:index], history[index+1:]...), nil
	}
	return history, nil
}

// ReadVerifiedRequestManifest 校验归档包摘要并解出对应版本的协议清单。
func ReadVerifiedRequestManifest(packageDir, id string, release RequestPackageVersion, enabled bool) (*protocol.Manifest, error) {
	digest, err := hex.DecodeString(release.SHA256)
	if err != nil || len(digest) != sha256.Size {
		return nil, fmt.Errorf("请求插件 %s@%s 包摘要无效", id, release.Version)
	}
	data, err := os.ReadFile(filepath.Join(packageDir, release.SHA256+".yingce-plugin"))
	if err != nil {
		return nil, fmt.Errorf("读取请求插件 %s@%s：%w", id, release.Version, err)
	}
	if HashBytes(data) != release.SHA256 {
		return nil, fmt.Errorf("请求插件 %s@%s 包摘要校验失败", id, release.Version)
	}
	pkg, err := protocol.InspectPluginPackage(data)
	if err != nil {
		return nil, err
	}
	if pkg.Manifest.Metadata.ID != id || pkg.Manifest.Metadata.Version != release.Version {
		return nil, fmt.Errorf("请求插件 %s@%s 与原包清单不符", id, release.Version)
	}
	pkg.Manifest.Metadata.Enabled = enabled
	return &pkg.Manifest, nil
}

// ReadRegistry 读取并校验 plugin_registry.json。
func ReadRegistry(registryPath string) ([]RegistryRecord, error) {
	data, err := os.ReadFile(registryPath)
	if errors.Is(err, os.ErrNotExist) {
		return []RegistryRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	if len(data) > ManifestMaxBytes*64 {
		return nil, fmt.Errorf("插件 registry 超过大小限制")
	}
	var records []RegistryRecord
	if err := json.Unmarshal(data, &records); err != nil {
		return nil, fmt.Errorf("读取插件 registry 失败：%w", err)
	}
	return records, nil
}

// WriteRegistry 原子持久化 plugin_registry.json。
func WriteRegistry(registryPath string, records []RegistryRecord) error {
	data, err := json.MarshalIndent(records, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomic(registryPath, data)
}

// WriteFileAtomic 通过临时文件 + fsync + rename 原子落盘插件相关文件。
func WriteFileAtomic(path string, data []byte) error {
	temporary, err := os.CreateTemp(filepath.Dir(path), ".plugin-*.tmp")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return err
	}
	if _, err := temporary.Write(data); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return err
	}
	if err := temporary.Close(); err != nil {
		return err
	}
	return os.Rename(temporaryPath, path)
}
