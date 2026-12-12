package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// GlobalConfigDefaults 集中管理全站前台共用的默认画幅、清晰度与分页规格，
// 替代分散在各个前端页面里的硬编码常量。
type GlobalConfigDefaults struct {
	AspectRatios     []string       `json:"aspectRatios"`
	ImageResolutions []string       `json:"imageResolutions"`
	VideoResolutions []string       `json:"videoResolutions"`
	Pagination       map[string]int `json:"pagination"`
}

// GlobalConfigBootstrap 是全站全局唯一配置聚合快照（GET /api/v1/config/bootstrap）。
// 底层完全复用既有配置表与领域服务，不改动任何历史表结构，同时对外提供单一 ETag 缓存入口。
type GlobalConfigBootstrap struct {
	Revision          string                      `json:"revision"`
	Appearance        *PublicAppearanceSetting    `json:"appearance"`
	OutboundUserAgent string                      `json:"outboundUserAgent"`
	Auth              *PublicAuthSettings         `json:"auth"`
	Features          *PublicFeatureAvailability  `json:"features"`
	Limits            *PublicRuntimeLimits        `json:"limits"`
	DrawingEngine     *PublicDrawingEngineSetting `json:"drawingEngine"`
	Defaults          GlobalConfigDefaults        `json:"defaults"`
}

func defaultGlobalConfigDefaults() GlobalConfigDefaults {
	return GlobalConfigDefaults{
		AspectRatios:     []string{"1:1", "16:9", "9:16", "4:3", "3:4", "3:2", "2:3", "21:9"},
		ImageResolutions: []string{"1k", "2k", "4k"},
		VideoResolutions: []string{"480p", "720p", "1080p"},
		Pagination: map[string]int{
			"default": 20,
			"assets":  40,
			"admin":   20,
		},
	}
}

// GlobalConfigBootstrap 汇总站点外观、动态 UA、登录能力、功能开关、运行限额与画板引擎。
// 使用短时内存热缓存 + 写操作主动失效，将原本 6 次串行数据库查询与哈希计算降为 O(1) 内存命中。
func (s *Service) GlobalConfigBootstrap() (*GlobalConfigBootstrap, error) {
	now := time.Now()
	s.hotCaches.bootstrapMu.RLock()
	if s.hotCaches.bootstrap != nil && now.Sub(s.hotCaches.bootstrapAt) < globalConfigBootstrapCacheTTL {
		cached := cloneGlobalConfigBootstrap(s.hotCaches.bootstrap)
		s.hotCaches.bootstrapMu.RUnlock()
		return cached, nil
	}
	s.hotCaches.bootstrapMu.RUnlock()

	appearance, err := s.Appearance()
	if err != nil {
		return nil, err
	}
	authSettings, err := s.PublicAuthSettings()
	if err != nil {
		return nil, err
	}
	features, err := s.FeatureAvailability()
	if err != nil {
		return nil, err
	}
	limits, err := s.PublicRuntimeLimits()
	if err != nil {
		return nil, err
	}
	drawingEngine, err := s.DrawingEngineSetting()
	if err != nil {
		return nil, err
	}

	payload := &GlobalConfigBootstrap{
		Appearance:        appearance,
		OutboundUserAgent: s.OutboundUserAgent(),
		Auth:              authSettings,
		Features:          features,
		Limits:            limits,
		DrawingEngine:     drawingEngine,
		Defaults:          defaultGlobalConfigDefaults(),
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	payload.Revision = "v1-" + hex.EncodeToString(sum[:6])

	s.hotCaches.bootstrapMu.Lock()
	s.hotCaches.bootstrap = cloneGlobalConfigBootstrap(payload)
	s.hotCaches.bootstrapAt = time.Now()
	s.hotCaches.bootstrapMu.Unlock()
	return payload, nil
}
