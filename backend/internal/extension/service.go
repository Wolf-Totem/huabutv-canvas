package extension

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/outbound"
)

var extIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{1,47}$`)

type NavEntry struct {
	ID         string `json:"id"`
	ExtID      string `json:"extId"`
	Scope      string `json:"scope"` // workspace | admin
	Group      string `json:"group"`
	Title      string `json:"title"`
	Icon       string `json:"icon"`
	Path       string `json:"path"`
	RenderMode string `json:"renderMode"` // sdui | sandbox
	SchemaPath string `json:"schemaPath,omitempty"`
	SandboxURL string `json:"sandboxUrl,omitempty"`
}

type CanvasNodeSchema struct {
	Type        string          `json:"type"`
	ExtID       string          `json:"extId"`
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Icon        string          `json:"icon,omitempty"`
	ActionPath  string          `json:"actionPath,omitempty"`
	Fields      []SDUIFieldSpec `json:"fields"`
}

type SDUIFieldSpec struct {
	Name        string   `json:"name"`
	Label       string   `json:"label"`
	Type        string   `json:"type"` // text | textarea | number | select | switch
	Required    bool     `json:"required,omitempty"`
	Placeholder string   `json:"placeholder,omitempty"`
	Default     any      `json:"default,omitempty"`
	Options     []string `json:"options,omitempty"`
}

type SDUIPageSpec struct {
	Title       string          `json:"title"`
	Description string          `json:"description,omitempty"`
	Kind        string          `json:"kind"` // form | table | workbench | cards
	SubmitPath  string          `json:"submitPath,omitempty"`
	DataPath    string          `json:"dataPath,omitempty"`
	Fields      []SDUIFieldSpec `json:"fields,omitempty"`
	Columns     []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
	} `json:"columns,omitempty"`
	StaticRows []map[string]any `json:"staticRows,omitempty"`
}

type Manifest struct {
	Description string                  `json:"description,omitempty"`
	Nav         []NavEntry              `json:"nav,omitempty"`
	CanvasNodes []CanvasNodeSchema      `json:"canvasNodes,omitempty"`
	Pages       map[string]SDUIPageSpec `json:"pages,omitempty"`
}

type Record struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Version      string     `json:"version"`
	Kind         string     `json:"kind"` // sdui | sidecar | sandbox
	BaseURL      string     `json:"baseUrl,omitempty"`
	HasSecret    bool       `json:"hasSecret"`
	Manifest     Manifest   `json:"manifest"`
	Permissions  []string   `json:"permissions"`
	Enabled      bool       `json:"enabled"`
	HealthStatus string     `json:"healthStatus"`
	LastHealthAt *time.Time `json:"lastHealthAt,omitempty"`
	UpdatedAt    time.Time  `json:"updatedAt"`
}

type BootstrapData struct {
	WorkspaceNav []NavEntry         `json:"workspaceNav"`
	AdminNav     []NavEntry         `json:"adminNav"`
	CanvasNodes  []CanvasNodeSchema `json:"canvasNodes"`
}

type Service struct {
	db             *database.DB
	crypto         *kernel.Crypto
	internalClient *http.Client
	onChange       func()
}

func NewService(db *database.DB, crypto *kernel.Crypto) *Service {
	return &Service{
		db:             db,
		crypto:         crypto,
		internalClient: outbound.NewInternalClient(30 * time.Second),
	}
}

func (s *Service) SetChangeHook(fn func()) {
	s.onChange = fn
}

// EnsureBuiltinDemo registers a clean, disabled-or-enabled server-driven SDUI demo extension
// showcasing zero-core-code extensibility out of the box.
func (s *Service) EnsureBuiltinDemo(ctx context.Context) error {
	var exists string
	if err := s.db.QueryRow(ctx, `SELECT id FROM kernel_extensions WHERE id = 'prompt-studio'`).Scan(&exists); err == nil {
		return nil
	}
	demo := Manifest{
		Description: "内置示范扩展（零改动底座，纯后台 JSON 驱动渲染表单与画布节点）",
		Nav: []NavEntry{
			{
				ID:         "ext-prompt-studio",
				ExtID:      "prompt-studio",
				Scope:      "workspace",
				Group:      "extensions",
				Title:      "提示词工坊（扩展）",
				Icon:       "Sparkles",
				Path:       "/ext/prompt-studio/home",
				RenderMode: "sdui",
				SchemaPath: "home",
			},
		},
		CanvasNodes: []CanvasNodeSchema{
			{
				Type:        "ext:prompt-template",
				ExtID:       "prompt-studio",
				Title:       "镜头提示词卡片",
				Description: "由后台扩展动态注册的画布表单节点",
				Icon:        "Clapperboard",
				Fields: []SDUIFieldSpec{
					{Name: "scene", Label: "场景描述", Type: "textarea", Placeholder: "例如：雨夜霓虹街头，电影感特写"},
					{Name: "camera", Label: "景别运镜", Type: "select", Options: []string{"特写推镜", "中景跟拍", "全景航拍", "低角度仰拍"}, Default: "中景跟拍"},
					{Name: "lighting", Label: "光影风格", Type: "text", Placeholder: "赛博青橙 / 胶片暖光"},
				},
			},
		},
		Pages: map[string]SDUIPageSpec{
			"home": {
				Title:       "提示词工坊（SDUI 扩展示范）",
				Description: "本页面完全由底座后台 JSON 配置下发渲染，无需修改或重新编译前端底座代码。",
				Kind:        "cards",
				StaticRows: []map[string]any{
					{"name": "电影感人物特写", "category": "人像", "template": "85mm 镜头浅景深，自然逆光发丝光，真实皮肤纹理，电影级调色"},
					{"name": "赛博都市夜景", "category": "场景", "template": "雨后湿滑街道倒映霓虹灯，冷暖高对比，体积雾，电影宽银幕构图"},
					{"name": "国风工笔插画", "category": "风格", "template": "细腻宣纸质感，青绿山水配留白构图，柔和自然光，高细节线稿"},
				},
			},
		},
	}
	_, err := s.Upsert(ctx, UpsertInput{
		ID:          "prompt-studio",
		Name:        "提示词工坊（内置扩展示范）",
		Version:     "1.0.0",
		Kind:        "sdui",
		Manifest:    demo,
		Permissions: []string{"ui:workspace", "canvas:node"},
		Enabled:     true,
	})
	return err
}

type UpsertInput struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     string   `json:"version"`
	Kind        string   `json:"kind"`
	BaseURL     string   `json:"baseUrl"`
	Secret      string   `json:"secret"`
	Manifest    Manifest `json:"manifest"`
	Permissions []string `json:"permissions"`
	Enabled     bool     `json:"enabled"`
}

func (s *Service) Upsert(ctx context.Context, in UpsertInput) (*Record, error) {
	id := strings.ToLower(strings.TrimSpace(in.ID))
	if !extIDRe.MatchString(id) {
		return nil, kernel.BadRequest("invalid_ext_id", "扩展 ID 仅支持 2-48 位小写字母、数字、下划线或短横线")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return nil, kernel.BadRequest("invalid_ext_name", "扩展名称不能为空")
	}
	if in.Kind != "sdui" && in.Kind != "sidecar" && in.Kind != "sandbox" {
		return nil, kernel.BadRequest("invalid_ext_kind", "扩展类型仅支持 sdui / sidecar / sandbox")
	}
	if (in.Kind == "sidecar" || in.Kind == "sandbox") && strings.TrimSpace(in.BaseURL) != "" {
		parsed, err := url.Parse(strings.TrimSpace(in.BaseURL))
		if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
			return nil, kernel.BadRequest("invalid_base_url", "扩展服务地址必须是合法的 http/https URL")
		}
	}
	if in.Version == "" {
		in.Version = "1.0.0"
	}
	for i := range in.Manifest.Nav {
		in.Manifest.Nav[i].ExtID = id
	}
	for i := range in.Manifest.CanvasNodes {
		in.Manifest.CanvasNodes[i].ExtID = id
	}
	rawManifest, _ := json.Marshal(in.Manifest)
	rawPerms, _ := json.Marshal(in.Permissions)

	var secretEnc string
	if trimmed := strings.TrimSpace(in.Secret); trimmed != "" {
		var err error
		secretEnc, err = s.crypto.Encrypt("ext:"+id, trimmed)
		if err != nil {
			return nil, kernel.Internal("加密扩展密钥失败", err)
		}
	} else {
		_ = s.db.QueryRow(ctx, `SELECT secret_enc FROM kernel_extensions WHERE id = ?`, id).Scan(&secretEnc)
	}

	now := time.Now().UTC()
	_, err := s.db.Exec(ctx, `
		INSERT INTO kernel_extensions(id, name, version, kind, base_url, secret_enc, manifest_json, permissions_json, enabled, health_status, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, 'ready', ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			version = excluded.version,
			kind = excluded.kind,
			base_url = excluded.base_url,
			secret_enc = excluded.secret_enc,
			manifest_json = excluded.manifest_json,
			permissions_json = excluded.permissions_json,
			enabled = excluded.enabled,
			updated_at = excluded.updated_at
	`, id, name, in.Version, in.Kind, strings.TrimRight(strings.TrimSpace(in.BaseURL), "/"), secretEnc, string(rawManifest), string(rawPerms), in.Enabled, now, now)
	if err != nil {
		return nil, kernel.Internal("保存扩展失败", err)
	}
	if s.onChange != nil {
		s.onChange()
	}
	return s.Get(ctx, id)
}

func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.db.Exec(ctx, `DELETE FROM kernel_extensions WHERE id = ?`, id)
	if err != nil {
		return kernel.Internal("删除扩展失败", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return kernel.NotFound("ext_not_found", "扩展不存在")
	}
	if s.onChange != nil {
		s.onChange()
	}
	return nil
}

func (s *Service) Get(ctx context.Context, id string) (*Record, error) {
	var r Record
	var secretEnc, rawManifest, rawPerms string
	var lastHealth sql.NullTime
	err := s.db.QueryRow(ctx, `
		SELECT id, name, version, kind, base_url, secret_enc, manifest_json, permissions_json, enabled, health_status, last_health_at, updated_at
		FROM kernel_extensions WHERE id = ?
	`, id).Scan(&r.ID, &r.Name, &r.Version, &r.Kind, &r.BaseURL, &secretEnc, &rawManifest, &rawPerms, &r.Enabled, &r.HealthStatus, &lastHealth, &r.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("ext_not_found", "扩展不存在")
	}
	if err != nil {
		return nil, kernel.Internal("查询扩展失败", err)
	}
	r.HasSecret = secretEnc != ""
	_ = json.Unmarshal([]byte(rawManifest), &r.Manifest)
	_ = json.Unmarshal([]byte(rawPerms), &r.Permissions)
	if lastHealth.Valid {
		t := lastHealth.Time
		r.LastHealthAt = &t
	}
	return &r, nil
}

func (s *Service) List(ctx context.Context) ([]Record, error) {
	rows, err := s.db.Query(ctx, `
		SELECT id, name, version, kind, base_url, secret_enc, manifest_json, permissions_json, enabled, health_status, last_health_at, updated_at
		FROM kernel_extensions ORDER BY created_at ASC
	`)
	if err != nil {
		return nil, kernel.Internal("查询扩展列表失败", err)
	}
	defer rows.Close()
	var list []Record
	for rows.Next() {
		var r Record
		var secretEnc, rawManifest, rawPerms string
		var lastHealth sql.NullTime
		if err := rows.Scan(&r.ID, &r.Name, &r.Version, &r.Kind, &r.BaseURL, &secretEnc, &rawManifest, &rawPerms, &r.Enabled, &r.HealthStatus, &lastHealth, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.HasSecret = secretEnc != ""
		_ = json.Unmarshal([]byte(rawManifest), &r.Manifest)
		_ = json.Unmarshal([]byte(rawPerms), &r.Permissions)
		if lastHealth.Valid {
			t := lastHealth.Time
			r.LastHealthAt = &t
		}
		list = append(list, r)
	}
	return list, nil
}

func (s *Service) BootstrapData(ctx context.Context, isAdmin bool) (BootstrapData, error) {
	list, err := s.List(ctx)
	if err != nil {
		return BootstrapData{}, err
	}
	out := BootstrapData{
		WorkspaceNav: []NavEntry{},
		AdminNav:     []NavEntry{},
		CanvasNodes:  []CanvasNodeSchema{},
	}
	for _, r := range list {
		if !r.Enabled {
			continue
		}
		for _, nav := range r.Manifest.Nav {
			if nav.Scope == "admin" {
				if isAdmin {
					out.AdminNav = append(out.AdminNav, nav)
				}
			} else {
				out.WorkspaceNav = append(out.WorkspaceNav, nav)
			}
		}
		out.CanvasNodes = append(out.CanvasNodes, r.Manifest.CanvasNodes...)
	}
	return out, nil
}

func (s *Service) GetSDUIPage(ctx context.Context, extID, pageKey string) (*SDUIPageSpec, error) {
	rec, err := s.Get(ctx, extID)
	if err != nil {
		return nil, err
	}
	if !rec.Enabled {
		return nil, kernel.Forbidden("ext_disabled", "该扩展未启用")
	}
	if rec.Manifest.Pages != nil {
		if page, ok := rec.Manifest.Pages[pageKey]; ok {
			return &page, nil
		}
	}
	return nil, kernel.NotFound("sdui_page_not_found", "未找到该扩展页面定义")
}

// ProxyRequest forwards authenticated requests to a registered Sidecar extension with HMAC-signed user identity.
func (s *Service) ProxyRequest(ctx context.Context, extID, subpath, method, rawQuery, contentType string, body io.Reader, userID, userRole string) (int, http.Header, []byte, error) {
	var baseURL, secretEnc string
	var enabled bool
	err := s.db.QueryRow(ctx, `SELECT base_url, secret_enc, enabled FROM kernel_extensions WHERE id = ?`, extID).Scan(&baseURL, &secretEnc, &enabled)
	if err == sql.ErrNoRows {
		return 0, nil, nil, kernel.NotFound("ext_not_found", "扩展不存在")
	}
	if err != nil {
		return 0, nil, nil, kernel.Internal("查询扩展失败", err)
	}
	if !enabled || baseURL == "" {
		return 0, nil, nil, kernel.Forbidden("ext_unavailable", "该扩展未启用或未配置服务地址")
	}
	secret := ""
	if secretEnc != "" {
		secret, _ = s.crypto.Decrypt("ext:"+extID, secretEnc)
	}

	target := strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(subpath, "/")
	if rawQuery != "" {
		target += "?" + rawQuery
	}
	req, err := http.NewRequestWithContext(ctx, method, target, body)
	if err != nil {
		return 0, nil, nil, kernel.BadRequest("invalid_ext_request", "构造扩展请求失败")
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	ts := strconv.FormatInt(time.Now().UTC().Unix(), 10)
	req.Header.Set("X-Kernel-Ext-ID", extID)
	req.Header.Set("X-Kernel-User-ID", userID)
	req.Header.Set("X-Kernel-User-Role", userRole)
	req.Header.Set("X-Kernel-Timestamp", ts)
	if secret != "" {
		mac := hmac.New(sha256.New, []byte(secret))
		_, _ = fmt.Fprintf(mac, "%s|%s|%s|%s", extID, userID, userRole, ts)
		req.Header.Set("X-Kernel-Signature", hex.EncodeToString(mac.Sum(nil)))
	}

	resp, err := s.internalClient.Do(req)
	if err != nil {
		return 0, nil, nil, kernel.ServiceUnavailable("扩展服务暂时不可达，请稍后再试")
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return 0, nil, nil, kernel.Internal("读取扩展响应失败", err)
	}
	return resp.StatusCode, resp.Header, data, nil
}
