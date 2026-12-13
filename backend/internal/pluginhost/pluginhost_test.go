package pluginhost

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/protocol"
)

func TestPluginHostRegistryRoundTripAndHelpers(t *testing.T) {
	if !IsSupportedPackageFileName("gway.yingce-plugin") || !IsSupportedPackageFileName("custom.HUABUTV-PLUGIN") {
		t.Fatal("expected supported plugin archive extensions")
	}
	if IsSupportedPackageFileName("malware.zip") {
		t.Fatal("unexpected support for .zip")
	}
	if !IsBuiltInSource(OriginOfficial) || !IsBuiltInSource(OriginSystem) || IsBuiltInSource(OriginUploaded) {
		t.Fatal("unexpected IsBuiltInSource classification")
	}

	dir := t.TempDir()
	registryPath := filepath.Join(dir, "plugin_registry.json")
	empty, err := ReadRegistry(registryPath)
	if err != nil || len(empty) != 0 {
		t.Fatalf("missing registry should return empty slice, got len=%d err=%v", len(empty), err)
	}

	want := []RegistryRecord{{
		ID:            "demo-protocol",
		Raw:           json.RawMessage(`{"metadata":{"id":"demo-protocol","version":"1.0.0"}}`),
		Source:        OriginUploaded,
		PackagePath:   "abc.yingce-plugin",
		PackageSHA256: HashBytes([]byte("v1")),
	}}
	if err := WriteRegistry(registryPath, want); err != nil {
		t.Fatalf("WriteRegistry failed: %v", err)
	}
	got, err := ReadRegistry(registryPath)
	if err != nil || len(got) != 1 || got[0].ID != "demo-protocol" || got[0].PackageSHA256 != want[0].PackageSHA256 {
		t.Fatalf("ReadRegistry mismatch: got=%+v err=%v", got, err)
	}
}

func TestRetainRequestPackageArchivesVersionsAndRejectsTamperedSameVersion(t *testing.T) {
	prevManifest := protocol.Manifest{
		Metadata:    protocol.Metadata{ID: "demo", Version: "1.0.0"},
		Contributes: protocol.ManifestContributions{Providers: []protocol.ManifestProvider{{ID: "demo-chat"}}},
	}
	rawPrev, _ := json.Marshal(prevManifest)
	record := RegistryRecord{
		ID:            "demo",
		Raw:           rawPrev,
		PackagePath:   "hash1.yingce-plugin",
		PackageSHA256: "hash1",
	}

	// 同版本不同摘要必须报冲突
	if _, err := RetainRequestPackage(record, prevManifest, "hash-different"); err == nil {
		t.Fatal("expected conflict for same version with different digest")
	}

	// 升级新版本应归档旧版本
	nextManifest := prevManifest
	nextManifest.Metadata.Version = "1.1.0"
	history, err := RetainRequestPackage(record, nextManifest, "hash2")
	if err != nil || len(history) != 1 || history[0].Version != "1.0.0" || history[0].SHA256 != "hash1" {
		t.Fatalf("expected archived v1.0.0, got history=%+v err=%v", history, err)
	}
}

func TestSelfCheckModuleReportsHealthyAndErrors(t *testing.T) {
	okMod := SelfCheckModule(nil, func() []View {
		return []View{{Manifest: ManifestView{ID: "gway"}, Status: "active"}}
	})
	host := kernel.NewModuleHost()
	if err := host.Register(okMod); err != nil {
		t.Fatal(err)
	}
	reports := host.SelfCheckAll(context.Background())
	if len(reports) != 1 || !reports[0].OK || reports[0].Checked != 1 {
		t.Fatalf("expected healthy plugin-host self-check, got %+v", reports)
	}

	errHost := kernel.NewModuleHost()
	_ = errHost.Register(SelfCheckModule(errors.New("broken"), nil))
	errReports := errHost.SelfCheckAll(context.Background())
	if len(errReports) != 1 || errReports[0].OK || len(errReports[0].Issues) != 1 {
		t.Fatalf("expected failed plugin-host self-check, got %+v", errReports)
	}
}
