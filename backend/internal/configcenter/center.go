package configcenter

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/outbound"
)

const secretPlaceholder = "********"

var AllDomains = []string{"appearance", "auth", "features", "limits", "billing", "storage", "defaults", "runtime"}

type AfterSaveHook func(ctx context.Context, domain string, snap Snapshot)

type Center struct {
	db              *database.DB
	crypto          *kernel.Crypto
	defaultHomepage string

	mu    sync.RWMutex
	cache *Snapshot
	hooks []AfterSaveHook
}

func New(db *database.DB, crypto *kernel.Crypto, defaultHomepage string) *Center {
	return &Center{
		db:              db,
		crypto:          crypto,
		defaultHomepage: strings.TrimSpace(defaultHomepage),
	}
}

func (c *Center) OnAfterSave(fn AfterSaveHook) {
	c.mu.Lock()
	c.hooks = append(c.hooks, fn)
	c.mu.Unlock()
}

func (c *Center) Invalidate() {
	c.mu.Lock()
	c.cache = nil
	c.mu.Unlock()
}

func (c *Center) Snapshot(ctx context.Context) (Snapshot, error) {
	c.mu.RLock()
	if c.cache != nil {
		cp := cloneSnapshot(*c.cache)
		c.mu.RUnlock()
		return cp, nil
	}
	c.mu.RUnlock()

	snap, err := c.loadFromDB(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	c.mu.Lock()
	c.cache = &snap
	c.mu.Unlock()
	return cloneSnapshot(snap), nil
}

func (c *Center) OutboundUserAgent() string {
	snap, err := c.Snapshot(context.Background())
	if err != nil {
		return outbound.DefaultUserAgentToken + "/1.0"
	}
	home := snap.Appearance.HomepageURL
	if strings.TrimSpace(home) == "" {
		home = c.defaultHomepage
	}
	return outbound.FormatUserAgent(snap.Appearance.BrandSlug, snap.Appearance.BrandName, home)
}

func (c *Center) loadFromDB(ctx context.Context) (Snapshot, error) {
	snap := defaultSnapshot(c.defaultHomepage)
	rows, err := c.db.Query(ctx, `SELECT domain_key, value_json, revision FROM global_configs`)
	if err != nil {
		return snap, err
	}
	defer rows.Close()

	var maxRev int64 = 1
	for rows.Next() {
		var key, raw string
		var rev int64
		if err := rows.Scan(&key, &raw, &rev); err != nil {
			return snap, err
		}
		if rev > maxRev {
			maxRev = rev
		}
		switch key {
		case "appearance":
			_ = json.Unmarshal([]byte(raw), &snap.Appearance)
		case "auth":
			_ = json.Unmarshal([]byte(raw), &snap.Auth)
		case "features":
			var m map[string]bool
			if json.Unmarshal([]byte(raw), &m) == nil && m != nil {
				for k, v := range m {
					snap.Features[k] = v
				}
			}
		case "limits":
			_ = json.Unmarshal([]byte(raw), &snap.Limits)
		case "billing":
			_ = json.Unmarshal([]byte(raw), &snap.Billing)
		case "storage":
			_ = json.Unmarshal([]byte(raw), &snap.Storage)
			if snap.Storage.SecretAccessKey != "" {
				if plain, decErr := c.crypto.Decrypt("config:storage", snap.Storage.SecretAccessKey); decErr == nil {
					snap.Storage.SecretAccessKey = plain
				}
			}
		case "defaults":
			_ = json.Unmarshal([]byte(raw), &snap.Defaults)
		case "runtime":
			_ = json.Unmarshal([]byte(raw), &snap.Runtime)
		}
	}
	if err := rows.Err(); err != nil {
		return snap, err
	}
	snap.Revision = maxRev
	normalizeSnapshot(&snap, c.defaultHomepage)
	return snap, nil
}

func normalizeSnapshot(s *Snapshot, defaultHomepage string) {
	if strings.TrimSpace(s.Appearance.BrandName) == "" {
		s.Appearance.BrandName = "HuabuTV Canvas"
	}
	if strings.TrimSpace(s.Appearance.BrandSlug) == "" {
		s.Appearance.BrandSlug = "huabutv-canvas"
	}
	if strings.TrimSpace(s.Appearance.HomepageURL) == "" {
		s.Appearance.HomepageURL = defaultHomepage
	}
	if s.Appearance.DefaultTheme != "light" && s.Appearance.DefaultTheme != "dark" && s.Appearance.DefaultTheme != "system" {
		s.Appearance.DefaultTheme = "system"
	}
	if s.Auth.SessionTTLHours < 1 {
		s.Auth.SessionTTLHours = 168
	}
	if s.Auth.PasswordMinLength < 6 {
		s.Auth.PasswordMinLength = 8
	}
	if s.Limits.ActiveTaskLimit < 1 {
		s.Limits.ActiveTaskLimit = 5
	}
	if s.Limits.ResourceUploadMB < 1 {
		s.Limits.ResourceUploadMB = 50
	}
	if s.Limits.StoredFileGB < 1 {
		s.Limits.StoredFileGB = 10
	}
	if s.Limits.AvatarMaxMB < 1 {
		s.Limits.AvatarMaxMB = 5
	}
	if s.Limits.AttachmentMaxMB < 1 {
		s.Limits.AttachmentMaxMB = 20
	}
	if s.Limits.MaxCanvasNodes < 50 {
		s.Limits.MaxCanvasNodes = 500
	}
	if s.Billing.CreditScale <= 0 {
		s.Billing.CreditScale = 1_000_000
	}
	if s.Billing.Currency == "" {
		s.Billing.Currency = "CNY"
	}
	if s.Billing.USDCNYRate <= 0 {
		s.Billing.USDCNYRate = 7.2
	}
	if s.Storage.Driver != "s3" {
		s.Storage.Driver = "local"
	}
	if len(s.Defaults.AspectRatios) == 0 {
		s.Defaults.AspectRatios = []string{"1:1", "16:9", "9:16", "4:3", "3:4"}
	}
	if len(s.Defaults.ImageResolutions) == 0 {
		s.Defaults.ImageResolutions = []string{"1k", "2k", "4k"}
	}
	if len(s.Defaults.VideoResolutions) == 0 {
		s.Defaults.VideoResolutions = []string{"480p", "720p", "1080p"}
	}
	if s.Defaults.Pagination.Default <= 0 {
		s.Defaults.Pagination.Default = 20
	}
	if s.Defaults.Pagination.Assets <= 0 {
		s.Defaults.Pagination.Assets = 40
	}
	if s.Defaults.Pagination.Admin <= 0 {
		s.Defaults.Pagination.Admin = 20
	}
	if s.Runtime.WorkerConcurrency < 1 {
		s.Runtime.WorkerConcurrency = 4
	}
	if s.Runtime.ChannelConcurrency < 1 {
		s.Runtime.ChannelConcurrency = 4
	}
	if s.Runtime.TaskTimeoutSeconds < 30 {
		s.Runtime.TaskTimeoutSeconds = 300
	}
}

func cloneSnapshot(s Snapshot) Snapshot {
	cp := s
	cp.Features = maps.Clone(s.Features)
	cp.Defaults.AspectRatios = append([]string(nil), s.Defaults.AspectRatios...)
	cp.Defaults.ImageResolutions = append([]string(nil), s.Defaults.ImageResolutions...)
	cp.Defaults.VideoResolutions = append([]string(nil), s.Defaults.VideoResolutions...)
	return cp
}

func (c *Center) AdminDomains(ctx context.Context, domains []string) (map[string]any, int64, error) {
	snap, err := c.Snapshot(ctx)
	if err != nil {
		return nil, 0, err
	}
	if len(domains) == 0 {
		domains = AllDomains
	}
	out := make(map[string]any, len(domains))
	for _, d := range domains {
		val, err := domainValue(snap, d, true)
		if err != nil {
			return nil, 0, err
		}
		out[d] = val
	}
	return out, snap.Revision, nil
}

func (c *Center) AdminDomain(ctx context.Context, domain string) (any, int64, error) {
	snap, err := c.Snapshot(ctx)
	if err != nil {
		return nil, 0, err
	}
	val, err := domainValue(snap, domain, true)
	return val, snap.Revision, err
}

func domainValue(snap Snapshot, domain string, maskSecrets bool) (any, error) {
	switch domain {
	case "appearance":
		return snap.Appearance, nil
	case "auth":
		return snap.Auth, nil
	case "features":
		return snap.Features, nil
	case "limits":
		return snap.Limits, nil
	case "billing":
		return snap.Billing, nil
	case "storage":
		st := snap.Storage
		if maskSecrets && st.SecretAccessKey != "" {
			st.SecretAccessKey = secretPlaceholder
		}
		return st, nil
	case "defaults":
		return snap.Defaults, nil
	case "runtime":
		return snap.Runtime, nil
	default:
		return nil, kernel.BadRequest("unknown_config_domain", "未知的配置域: "+domain)
	}
}

func (c *Center) UpdateDomain(ctx context.Context, domain string, rawBody []byte, actorID string) (any, int64, error) {
	cur, err := c.Snapshot(ctx)
	if err != nil {
		return nil, 0, err
	}
	next := cloneSnapshot(cur)
	var persistPayload any

	switch domain {
	case "appearance":
		if err := json.Unmarshal(rawBody, &next.Appearance); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "外观配置格式错误")
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Appearance
	case "auth":
		if err := json.Unmarshal(rawBody, &next.Auth); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "认证配置格式错误")
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Auth
	case "features":
		var incoming map[string]bool
		if err := json.Unmarshal(rawBody, &incoming); err != nil || incoming == nil {
			return nil, 0, kernel.BadRequest("invalid_json", "功能开关必须是键值对象")
		}
		next.Features = incoming
		persistPayload = next.Features
	case "limits":
		if err := json.Unmarshal(rawBody, &next.Limits); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "配额限制格式错误")
		}
		if next.Limits.ResourceUploadMB > 1024 {
			return nil, 0, kernel.BadRequest("invalid_limit", "单文件上传上限不能超过 1024MB")
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Limits
	case "billing":
		if err := json.Unmarshal(rawBody, &next.Billing); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "账务配置格式错误")
		}
		if next.Billing.CreditScale <= 0 {
			next.Billing.CreditScale = 1_000_000
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Billing
	case "storage":
		var incoming StorageConfig
		if err := json.Unmarshal(rawBody, &incoming); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "存储配置格式错误")
		}
		if incoming.SecretAccessKey == "" || incoming.SecretAccessKey == secretPlaceholder {
			incoming.SecretAccessKey = cur.Storage.SecretAccessKey
		}
		next.Storage = incoming
		normalizeSnapshot(&next, c.defaultHomepage)
		toStore := next.Storage
		if toStore.SecretAccessKey != "" {
			enc, encErr := c.crypto.Encrypt("config:storage", toStore.SecretAccessKey)
			if encErr != nil {
				return nil, 0, kernel.Internal("加密存储密钥失败", encErr)
			}
			toStore.SecretAccessKey = enc
		}
		persistPayload = toStore
	case "defaults":
		if err := json.Unmarshal(rawBody, &next.Defaults); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "全局默认参数格式错误")
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Defaults
	case "runtime":
		if err := json.Unmarshal(rawBody, &next.Runtime); err != nil {
			return nil, 0, kernel.BadRequest("invalid_json", "运行策略格式错误")
		}
		if next.Runtime.WorkerConcurrency > 64 || next.Runtime.ChannelConcurrency > 64 {
			return nil, 0, kernel.BadRequest("invalid_runtime", "并发上限不能超过 64")
		}
		normalizeSnapshot(&next, c.defaultHomepage)
		persistPayload = next.Runtime
	default:
		return nil, 0, kernel.BadRequest("unknown_config_domain", "未知的配置域: "+domain)
	}

	encoded, err := json.Marshal(persistPayload)
	if err != nil {
		return nil, 0, kernel.Internal("序列化配置失败", err)
	}
	nextRev := cur.Revision + 1
	next.Revision = nextRev
	now := time.Now().UTC()

	_, err = c.db.Exec(ctx, `
		INSERT INTO global_configs(domain_key, value_json, revision, updated_by, updated_at)
		VALUES(?, ?, ?, ?, ?)
		ON CONFLICT(domain_key) DO UPDATE SET
			value_json = excluded.value_json,
			revision = excluded.revision,
			updated_by = excluded.updated_by,
			updated_at = excluded.updated_at
	`, domain, string(encoded), nextRev, actorID, now)
	if err != nil {
		return nil, 0, kernel.Internal("保存全局配置失败", err)
	}

	c.mu.Lock()
	c.cache = &next
	hooks := append([]AfterSaveHook(nil), c.hooks...)
	c.mu.Unlock()

	for _, h := range hooks {
		h(ctx, domain, cloneSnapshot(next))
	}
	val, _ := domainValue(next, domain, true)
	return val, nextRev, nil
}

func (c *Center) BuildBootstrap(ctx context.Context, session any, extensions any) (BootstrapPayload, string, error) {
	snap, err := c.Snapshot(ctx)
	if err != nil {
		return BootstrapPayload{}, "", err
	}
	payload := BootstrapPayload{
		Appearance:        snap.Appearance,
		OutboundUserAgent: c.OutboundUserAgent(),
		Auth:              snap.Auth,
		Features:          snap.Features,
		Limits:            snap.Limits,
		Billing:           snap.Billing,
		Storage: PublicStorageInfo{
			Driver:        snap.Storage.Driver,
			PublicBaseURL: snap.Storage.PublicBaseURL,
		},
		Defaults:   snap.Defaults,
		Extensions: extensions,
		Session:    session,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	rev := fmt.Sprintf("v%d-%s", snap.Revision, hex.EncodeToString(sum[:6]))
	payload.Revision = rev
	etag := `"` + rev + `"`
	return payload, etag, nil
}
