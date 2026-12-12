package app

import (
	"testing"
	"time"
)

func TestHotCacheBrandedPluginsIsolationAndReuse(t *testing.T) {
	raw := []byte(`{"apiVersion":"v1","metadata":{"id":"demo.plugin","name":"Demo","version":"1.0.0","author":"影策官方","description":"影策测试插件","enabled":true}}`)
	rt := &pluginRuntime{
		plugins: map[string]pluginRecord{
			"demo.plugin": {
				Raw:    raw,
				Source: PluginOriginOfficial,
				Status: "enabled",
			},
		},
		generation: 1,
	}
	rt.cachedViews = []PluginView{rt.plugins["demo.plugin"].view()}

	svc := &Service{pluginRuntime: rt}
	first := svc.Plugins()
	if len(first) != 1 {
		t.Fatalf("expected 1 plugin, got %d", len(first))
	}
	if first[0].Manifest.Author == "影策官方" {
		t.Fatalf("expected brandized author, got %q", first[0].Manifest.Author)
	}
	// Mutating the returned slice must not pollute the hot cache.
	first[0].Manifest.Author = "mutated-by-caller"

	second := svc.Plugins()
	if len(second) != 1 || second[0].Manifest.Author == "mutated-by-caller" {
		t.Fatalf("cache was polluted by caller mutation: %+v", second)
	}

	// Bumping plugin runtime generation must rebuild branded cache.
	rt.mu.Lock()
	rt.cachedViews = append(rt.cachedViews, PluginView{
		Manifest: PluginManifestView{ID: "demo.second", Name: "Second", Author: "影策团队"},
		Status:   "enabled",
	})
	rt.generation++
	rt.mu.Unlock()

	third := svc.Plugins()
	if len(third) != 2 {
		t.Fatalf("expected 2 plugins after generation bump, got %d", len(third))
	}
}

func TestHotCacheCloneModelCatalogResponseIsolation(t *testing.T) {
	orig := &ModelCatalogResponse{
		Source: ModelCatalogSourceSystem,
		Models: []PublicLogicalModel{},
		Channels: []PublicChannelCatalog{
			{
				ID: "ch-1",
				Models: []PublicChannelModel{
					{
						ID:           "m-1",
						ModelKey:     "seedance",
						Availability: &PublicModelAvailability{SampleCount: 42},
					},
				},
			},
		},
		DisplayGroupOrder: []string{"video", "image"},
	}

	cloned := cloneModelCatalogResponse(orig)
	cloned.Channels[0].Models[0].Availability = nil
	cloned.DisplayGroupOrder[0] = "mutated"

	if orig.Channels[0].Models[0].Availability == nil {
		t.Fatal("mutating cloned catalog cleared original Availability")
	}
	if orig.DisplayGroupOrder[0] != "video" {
		t.Fatal("mutating cloned DisplayGroupOrder mutated original")
	}
}

func TestHotCacheInvalidationClearsBootstrapAndGuestCatalog(t *testing.T) {
	svc := &Service{}
	svc.hotCaches.bootstrap = &GlobalConfigBootstrap{Revision: "v1-test"}
	svc.hotCaches.bootstrapAt = time.Now()
	svc.hotCaches.guestCatalog = &ModelCatalogResponse{Source: ModelCatalogSourceSystem}
	svc.hotCaches.guestCatalogAt = time.Now()

	svc.invalidateGlobalConfigBootstrap()
	if svc.hotCaches.bootstrap != nil {
		t.Fatal("invalidateGlobalConfigBootstrap did not clear cache")
	}

	svc.invalidateGuestModelCatalog()
	if svc.hotCaches.guestCatalog != nil {
		t.Fatal("invalidateGuestModelCatalog did not clear cache")
	}
}
