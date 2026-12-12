package app

import (
	"sync"
	"time"
)

const (
	globalConfigBootstrapCacheTTL = 3 * time.Second
	guestModelCatalogCacheTTL     = 5 * time.Second
)

type providerCatalogCacheKey struct {
	scope              string
	capability         string
	includeUnavailable bool
}

type hotCacheState struct {
	brandedPluginsMu  sync.RWMutex
	brandedPluginsGen uint64
	brandedBrand      string
	brandedPlugins    []PluginView

	providerCatalogMu    sync.RWMutex
	providerCatalogGen   uint64
	providerCatalogBrand string
	providerCatalogs     map[providerCatalogCacheKey][]PluginProviderCatalogItem

	bootstrapMu sync.RWMutex
	bootstrap   *GlobalConfigBootstrap
	bootstrapAt time.Time

	guestCatalogMu          sync.RWMutex
	guestCatalog            *ModelCatalogResponse
	guestCatalogAt          time.Time
	guestCatalogRouteVer    int64
	guestCatalogGroupSnap   *userGroupSnapshot
	guestCatalogPluginGen   uint64
}

func (s *Service) invalidateGlobalConfigBootstrap() {
	if s == nil {
		return
	}
	s.hotCaches.bootstrapMu.Lock()
	s.hotCaches.bootstrap = nil
	s.hotCaches.bootstrapAt = time.Time{}
	s.hotCaches.bootstrapMu.Unlock()
}

func (s *Service) invalidateGuestModelCatalog() {
	if s == nil {
		return
	}
	s.hotCaches.guestCatalogMu.Lock()
	s.hotCaches.guestCatalog = nil
	s.hotCaches.guestCatalogAt = time.Time{}
	s.hotCaches.guestCatalogMu.Unlock()
}

func (s *Service) cachedBrandedPlugins() ([]PluginView, uint64, string) {
	if s == nil || s.pluginRuntime == nil {
		return []PluginView{}, 0, ""
	}
	rawViews, gen := s.pluginRuntime.snapshotViews()
	brand := s.appearanceBrandName()

	s.hotCaches.brandedPluginsMu.RLock()
	if s.hotCaches.brandedPlugins != nil && s.hotCaches.brandedPluginsGen == gen && s.hotCaches.brandedBrand == brand {
		cached := s.hotCaches.brandedPlugins
		s.hotCaches.brandedPluginsMu.RUnlock()
		return clonePluginViews(cached), gen, brand
	}
	s.hotCaches.brandedPluginsMu.RUnlock()

	built := make([]PluginView, len(rawViews))
	for index := range rawViews {
		view := brandizePluginViewWithBrand(rawViews[index], brand)
		view.Management = pluginManagementFromView(view)
		built[index] = view
	}

	s.hotCaches.brandedPluginsMu.Lock()
	s.hotCaches.brandedPlugins = built
	s.hotCaches.brandedPluginsGen = gen
	s.hotCaches.brandedBrand = brand
	s.hotCaches.brandedPluginsMu.Unlock()

	return clonePluginViews(built), gen, brand
}

func clonePluginViews(items []PluginView) []PluginView {
	if len(items) == 0 {
		return []PluginView{}
	}
	cloned := make([]PluginView, len(items))
	copy(cloned, items)
	return cloned
}

func cloneProviderCatalogItems(items []PluginProviderCatalogItem) []PluginProviderCatalogItem {
	if len(items) == 0 {
		return []PluginProviderCatalogItem{}
	}
	cloned := make([]PluginProviderCatalogItem, len(items))
	copy(cloned, items)
	return cloned
}

func (s *Service) getCachedProviderCatalog(gen uint64, brand, scope, capability string, includeUnavailable bool) ([]PluginProviderCatalogItem, bool) {
	if s == nil {
		return nil, false
	}
	key := providerCatalogCacheKey{scope: scope, capability: capability, includeUnavailable: includeUnavailable}
	s.hotCaches.providerCatalogMu.RLock()
	defer s.hotCaches.providerCatalogMu.RUnlock()
	if s.hotCaches.providerCatalogs == nil || s.hotCaches.providerCatalogGen != gen || s.hotCaches.providerCatalogBrand != brand {
		return nil, false
	}
	items, ok := s.hotCaches.providerCatalogs[key]
	if !ok {
		return nil, false
	}
	return cloneProviderCatalogItems(items), true
}

func (s *Service) setCachedProviderCatalog(gen uint64, brand, scope, capability string, includeUnavailable bool, items []PluginProviderCatalogItem) {
	if s == nil {
		return
	}
	key := providerCatalogCacheKey{scope: scope, capability: capability, includeUnavailable: includeUnavailable}
	s.hotCaches.providerCatalogMu.Lock()
	defer s.hotCaches.providerCatalogMu.Unlock()
	if s.hotCaches.providerCatalogs == nil || s.hotCaches.providerCatalogGen != gen || s.hotCaches.providerCatalogBrand != brand {
		s.hotCaches.providerCatalogs = make(map[providerCatalogCacheKey][]PluginProviderCatalogItem, 8)
		s.hotCaches.providerCatalogGen = gen
		s.hotCaches.providerCatalogBrand = brand
	}
	s.hotCaches.providerCatalogs[key] = cloneProviderCatalogItems(items)
}

func cloneGlobalConfigBootstrap(src *GlobalConfigBootstrap) *GlobalConfigBootstrap {
	if src == nil {
		return nil
	}
	cp := *src
	return &cp
}

func cloneModelCatalogResponse(src *ModelCatalogResponse) *ModelCatalogResponse {
	if src == nil {
		return nil
	}
	cp := &ModelCatalogResponse{
		Source: src.Source,
		Models: append([]PublicLogicalModel{}, src.Models...),
	}
	if len(src.DisplayGroupOrder) > 0 {
		cp.DisplayGroupOrder = append([]string(nil), src.DisplayGroupOrder...)
	}
	cp.Channels = make([]PublicChannelCatalog, len(src.Channels))
	for i := range src.Channels {
		ch := src.Channels[i]
		if len(ch.Models) > 0 {
			models := make([]PublicChannelModel, len(ch.Models))
			copy(models, ch.Models)
			ch.Models = models
		} else {
			ch.Models = []PublicChannelModel{}
		}
		cp.Channels[i] = ch
	}
	return cp
}

func (s *Service) pluginRuntimeGeneration() uint64 {
	if s == nil || s.pluginRuntime == nil {
		return 0
	}
	_, gen := s.pluginRuntime.snapshotViews()
	return gen
}
