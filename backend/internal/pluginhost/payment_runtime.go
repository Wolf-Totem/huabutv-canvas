package pluginhost

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"huabutv/backend/internal/protocol"
)

// readyPaymentRuntimes 记录本进程内已就绪的支付插件运行目录（摘要 -> 目录），
// 供同进程多目录测试直接硬链接复用，避免反复解压 6MB 可执行产物。
var readyPaymentRuntimes sync.Map

// MaterializePaymentBackendFromPackage 按摘要复用或按需解压本机平台支付插件后端。
func MaterializePaymentBackendFromPackage(packageDir, hash, backendEntry string, packageData []byte) (string, error) {
	digest := strings.ToLower(strings.TrimSpace(hash))
	root := filepath.Join(packageDir, "runtime", digest)
	entry := strings.TrimSpace(backendEntry)
	if len(digest) == sha256.Size*2 && PaymentRuntimeReady(root, digest, entry) {
		return root, nil
	}
	if len(digest) == sha256.Size*2 && linkReadyPaymentRuntime(packageDir, digest, entry) {
		return root, nil
	}
	defer func() { rememberPaymentRuntime(digest, root, entry) }()

	hostCandidates := make(map[string]struct{})
	for _, candidate := range protocol.PaymentRPCBackendCandidates(entry, runtime.GOOS, runtime.GOARCH) {
		hostCandidates[candidate] = struct{}{}
	}
	pkg, err := protocol.ParsePluginPackageFiles(packageData, func(name string) bool {
		if !strings.HasPrefix(name, "backend/") {
			return false
		}
		if _, host := hostCandidates[name]; host {
			return true
		}
		return !protocol.IsPaymentRPCBackendArtifact(entry, name)
	})
	if err != nil {
		return "", err
	}
	return MaterializePaymentBackend(packageDir, hash, pkg)
}

func rememberPaymentRuntime(digest, root, backendEntry string) {
	if PaymentRuntimeReady(root, digest, backendEntry) {
		readyPaymentRuntimes.Store(digest, root)
	}
}

func linkReadyPaymentRuntime(packageDir, digest, backendEntry string) bool {
	cached, ok := readyPaymentRuntimes.Load(digest)
	if !ok {
		return false
	}
	source := cached.(string)
	root := filepath.Join(packageDir, "runtime", digest)
	if source == root || !PaymentRuntimeReady(source, digest, backendEntry) {
		return false
	}
	runtimeRoot := filepath.Join(packageDir, "runtime")
	if err := os.MkdirAll(runtimeRoot, 0o700); err != nil {
		return false
	}
	temporaryRoot, err := os.MkdirTemp(runtimeRoot, ".payment-runtime-")
	if err != nil {
		return false
	}
	defer os.RemoveAll(temporaryRoot)
	linkErr := filepath.WalkDir(source, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(temporaryRoot, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		if !entry.Type().IsRegular() {
			return fmt.Errorf("unexpected runtime entry %q", rel)
		}
		return os.Link(path, target)
	})
	if linkErr != nil || os.Rename(temporaryRoot, root) != nil {
		return false
	}
	return PaymentRuntimeReady(root, digest, backendEntry)
}

// MaterializePaymentBackend 将已解析的支付插件后端文件原子落盘并写入就绪摘要标记。
func MaterializePaymentBackend(packageDir, hash string, pkg protocol.PluginPackage) (string, error) {
	digest := strings.ToLower(strings.TrimSpace(hash))
	if len(digest) != sha256.Size*2 {
		return "", errors.New("支付插件包摘要无效")
	}
	if _, err := hex.DecodeString(digest); err != nil {
		return "", errors.New("支付插件包摘要无效")
	}

	runtimeRoot := filepath.Join(packageDir, "runtime")
	root := filepath.Join(runtimeRoot, digest)
	backendEntry := strings.TrimSpace(pkg.Manifest.Runtime.BackendEntry)
	if PaymentRuntimeReady(root, digest, backendEntry) {
		return root, nil
	}
	if err := os.MkdirAll(runtimeRoot, 0o700); err != nil {
		return "", fmt.Errorf("创建支付插件运行目录失败：%w", err)
	}
	temporaryRoot, err := os.MkdirTemp(runtimeRoot, ".payment-runtime-")
	if err != nil {
		return "", fmt.Errorf("创建支付插件临时运行目录失败：%w", err)
	}
	defer os.RemoveAll(temporaryRoot)

	for name, content := range pkg.Files {
		if content == nil || !strings.HasPrefix(name, "backend/") || strings.HasSuffix(name, "/") {
			continue
		}
		target := filepath.Join(temporaryRoot, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(target, content, 0o700); err != nil {
			return "", fmt.Errorf("写入支付插件运行文件失败：%w", err)
		}
	}
	if err := os.WriteFile(filepath.Join(temporaryRoot, PaymentRuntimeReadyFile), []byte(digest+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("写入支付插件运行状态失败：%w", err)
	}
	if err := os.Rename(temporaryRoot, root); err != nil {
		if PaymentRuntimeReady(root, digest, backendEntry) {
			return root, nil
		}
		if removeErr := os.RemoveAll(root); removeErr != nil {
			return "", fmt.Errorf("清理未完成的支付插件运行目录失败：%w", removeErr)
		}
		if renameErr := os.Rename(temporaryRoot, root); renameErr != nil {
			return "", fmt.Errorf("发布支付插件运行目录失败：%w", renameErr)
		}
	}
	return root, nil
}

// PaymentRuntimeReady 校验指定摘要目录是否已完成落盘且包含可执行支付后端。
func PaymentRuntimeReady(root, digest, backendEntry string) bool {
	ready, err := os.ReadFile(filepath.Join(root, PaymentRuntimeReadyFile))
	if err != nil || strings.TrimSpace(string(ready)) != digest {
		return false
	}
	return protocol.HasAnyPaymentRPCBackend(backendEntry, paymentRuntimeBackendFiles(root))
}

func paymentRuntimeBackendFiles(root string) map[string][]byte {
	files := map[string][]byte{}
	backendRoot := filepath.Join(root, "backend")
	_ = filepath.WalkDir(backendRoot, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return nil
		}
		files[filepath.ToSlash(rel)] = []byte{1}
		return nil
	})
	return files
}
