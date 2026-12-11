package protocol

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/database"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/outbound"
)

type Manifest struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	Capability  string         `json:"capability"` // text | image | video | audio
	Description string         `json:"description"`
	Mode        string         `json:"mode"` // sync | async
	AuthHeader  string         `json:"authHeader,omitempty"`
	AuthPrefix  string         `json:"authPrefix,omitempty"`
	Create      OperationSpec  `json:"create"`
	Poll        *OperationSpec `json:"poll,omitempty"`
	Extract     ExtractSpec    `json:"extract"`
}

type OperationSpec struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"`
	Headers map[string]string `json:"headers,omitempty"`
	Body    map[string]any    `json:"body,omitempty"`
}

type ExtractSpec struct {
	TaskIDPath    string   `json:"taskIdPath,omitempty"`
	StatusPath    string   `json:"statusPath,omitempty"`
	SuccessValues []string `json:"successValues,omitempty"`
	FailedValues  []string `json:"failedValues,omitempty"`
	TextPath      string   `json:"textPath,omitempty"`
	MediaURLPaths []string `json:"mediaUrlPaths,omitempty"`
	ErrorPath     string   `json:"errorPath,omitempty"`
	ProgressPath  string   `json:"progressPath,omitempty"`
}

type PackageRecord struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Version    string    `json:"version"`
	Capability string    `json:"capability"`
	Manifest   Manifest  `json:"manifest"`
	Builtin    bool      `json:"builtin"`
	Enabled    bool      `json:"enabled"`
	SHA256     string    `json:"sha256"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type Engine struct {
	db       *database.DB
	outbound *outbound.Manager
}

func NewEngine(db *database.DB, ob *outbound.Manager) *Engine {
	return &Engine{db: db, outbound: ob}
}

func BuiltinManifests() []Manifest {
	return []Manifest{
		{
			ID:          "openai-chat-v1",
			Name:        "OpenAI 兼容对话协议",
			Version:     "1.0.0",
			Capability:  "text",
			Description: "标准 /v1/chat/completions 文本对话协议，兼容 OpenAI / 创无界 / DeepSeek / 通义等接口",
			Mode:        "sync",
			AuthHeader:  "Authorization",
			AuthPrefix:  "Bearer ",
			Create: OperationSpec{
				Method: "POST",
				Path:   "/v1/chat/completions",
				Body: map[string]any{
					"model": "{{model}}",
					"messages": []any{
						map[string]any{"role": "user", "content": "{{prompt}}"},
					},
				},
			},
			Extract: ExtractSpec{
				TextPath:  "choices.0.message.content",
				ErrorPath: "error.message",
			},
		},
		{
			ID:          "openai-image-v1",
			Name:        "OpenAI / 创无界图片协议",
			Version:     "1.0.0",
			Capability:  "image",
			Description: "标准 /v1/images/generations 图片生成协议，支持返回 URL 或 Base64",
			Mode:        "sync",
			AuthHeader:  "Authorization",
			AuthPrefix:  "Bearer ",
			Create: OperationSpec{
				Method: "POST",
				Path:   "/v1/images/generations",
				Body: map[string]any{
					"model":  "{{model}}",
					"prompt": "{{prompt}}",
					"size":   "{{size}}",
				},
			},
			Extract: ExtractSpec{
				MediaURLPaths: []string{"data.0.url"},
				ErrorPath:     "error.message",
			},
		},
		{
			ID:          "gemini-text-v1",
			Name:        "Gemini 原生文本协议",
			Version:     "1.0.0",
			Capability:  "text",
			Description: "Google Gemini generateContent 原生协议",
			Mode:        "sync",
			AuthHeader:  "x-goog-api-key",
			AuthPrefix:  "",
			Create: OperationSpec{
				Method: "POST",
				Path:   "/v1beta/models/{{model}}:generateContent",
				Body: map[string]any{
					"contents": []any{
						map[string]any{"parts": []any{map[string]any{"text": "{{prompt}}"}}},
					},
				},
			},
			Extract: ExtractSpec{
				TextPath:  "candidates.0.content.parts.0.text",
				ErrorPath: "error.message",
			},
		},
		{
			ID:          "async-video-v1",
			Name:        "通用异步视频协议（兼容创无界 / NewAPI）",
			Version:     "1.0.0",
			Capability:  "video",
			Description: "标准异步提交 + 轮询视频任务协议（POST /v1/videos + GET /v1/videos/{{taskId}}）",
			Mode:        "async",
			AuthHeader:  "Authorization",
			AuthPrefix:  "Bearer ",
			Create: OperationSpec{
				Method: "POST",
				Path:   "/v1/videos",
				Body: map[string]any{
					"model":        "{{model}}",
					"prompt":       "{{prompt}}",
					"aspect_ratio": "{{aspectRatio}}",
					"resolution":   "{{resolution}}",
				},
			},
			Poll: &OperationSpec{
				Method: "GET",
				Path:   "/v1/videos/{{taskId}}",
			},
			Extract: ExtractSpec{
				TaskIDPath:    "id",
				StatusPath:    "status",
				SuccessValues: []string{"completed", "succeeded", "success"},
				FailedValues:  []string{"failed", "error", "cancelled"},
				MediaURLPaths: []string{"video_url", "output.url", "data.url"},
				ErrorPath:     "error.message",
				ProgressPath:  "progress",
			},
		},
	}
}

func (e *Engine) EnsureBuiltins(ctx context.Context) error {
	now := time.Now().UTC()
	for _, m := range BuiltinManifests() {
		if err := ValidateManifest(m); err != nil {
			return err
		}
		raw, _ := json.Marshal(m)
		sum := sha256.Sum256(raw)
		_, err := e.db.Exec(ctx, `
			INSERT INTO protocol_packages(id, name, version, capability, manifest_json, builtin, enabled, sha256, created_at, updated_at)
			VALUES(?, ?, ?, ?, ?, TRUE, TRUE, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				name = excluded.name,
				version = excluded.version,
				manifest_json = excluded.manifest_json,
				sha256 = excluded.sha256,
				updated_at = excluded.updated_at
			WHERE protocol_packages.builtin = TRUE
		`, m.ID, m.Name, m.Version, m.Capability, string(raw), hex.EncodeToString(sum[:]), now, now)
		if err != nil {
			return err
		}
	}
	return nil
}

func ValidateManifest(m Manifest) error {
	if strings.TrimSpace(m.ID) == "" || strings.TrimSpace(m.Name) == "" {
		return kernel.BadRequest("invalid_manifest", "协议包 id 和 name 不能为空")
	}
	switch m.Capability {
	case "text", "image", "video", "audio":
	default:
		return kernel.BadRequest("invalid_capability", "capability 仅支持 text/image/video/audio")
	}
	if err := outbound.ValidateRelativePath(m.Create.Path); err != nil {
		return err
	}
	if m.Mode == "async" && m.Poll != nil {
		if err := outbound.ValidateRelativePath(m.Poll.Path); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) UpsertPackage(ctx context.Context, m Manifest, enabled bool) (*PackageRecord, error) {
	if err := ValidateManifest(m); err != nil {
		return nil, err
	}
	if m.Version == "" {
		m.Version = "1.0.0"
	}
	if m.Mode == "" {
		m.Mode = "sync"
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return nil, kernel.Internal("序列化协议包失败", err)
	}
	sum := sha256.Sum256(raw)
	sumHex := hex.EncodeToString(sum[:])
	now := time.Now().UTC()
	_, err = e.db.Exec(ctx, `
		INSERT INTO protocol_packages(id, name, version, capability, manifest_json, builtin, enabled, sha256, created_at, updated_at)
		VALUES(?, ?, ?, ?, ?, FALSE, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			version = excluded.version,
			capability = excluded.capability,
			manifest_json = excluded.manifest_json,
			enabled = excluded.enabled,
			sha256 = excluded.sha256,
			updated_at = excluded.updated_at
	`, m.ID, m.Name, m.Version, m.Capability, string(raw), enabled, sumHex, now, now)
	if err != nil {
		return nil, kernel.Internal("保存协议包失败", err)
	}
	return e.Get(ctx, m.ID)
}

func (e *Engine) Get(ctx context.Context, id string) (*PackageRecord, error) {
	var r PackageRecord
	var raw string
	err := e.db.QueryRow(ctx, `
		SELECT id, name, version, capability, manifest_json, builtin, enabled, sha256, updated_at
		FROM protocol_packages WHERE id = ?
	`, id).Scan(&r.ID, &r.Name, &r.Version, &r.Capability, &raw, &r.Builtin, &r.Enabled, &r.SHA256, &r.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, kernel.NotFound("protocol_not_found", "协议包不存在")
	}
	if err != nil {
		return nil, kernel.Internal("查询协议包失败", err)
	}
	_ = json.Unmarshal([]byte(raw), &r.Manifest)
	return &r, nil
}

func (e *Engine) List(ctx context.Context) ([]PackageRecord, error) {
	rows, err := e.db.Query(ctx, `
		SELECT id, name, version, capability, manifest_json, builtin, enabled, sha256, updated_at
		FROM protocol_packages ORDER BY builtin DESC, id ASC
	`)
	if err != nil {
		return nil, kernel.Internal("查询协议包列表失败", err)
	}
	defer rows.Close()
	var list []PackageRecord
	for rows.Next() {
		var r PackageRecord
		var raw string
		if err := rows.Scan(&r.ID, &r.Name, &r.Version, &r.Capability, &raw, &r.Builtin, &r.Enabled, &r.SHA256, &r.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &r.Manifest)
		list = append(list, r)
	}
	return list, nil
}

type ExecuteInput struct {
	BaseURL  string
	APIKey   string
	ProxyURL string
	Headers  map[string]string
	Vars     map[string]string
	Timeout  time.Duration
}

type ExecuteResult struct {
	StatusCode int
	RawBody    map[string]any
	TaskID     string
	Status     string
	Text       string
	MediaURLs  []string
	Progress   int
	ErrorMsg   string
	RequestID  string
	LatencyMs  int64
}

func (e *Engine) ExecuteOperation(ctx context.Context, m Manifest, op OperationSpec, in ExecuteInput) (*ExecuteResult, error) {
	base := strings.TrimRight(strings.TrimSpace(in.BaseURL), "/")
	if _, err := e.outbound.ValidateURL(ctx, base); err != nil {
		return nil, err
	}
	lookup := func(k string) string { return in.Vars[k] }
	relPath := outbound.InterpolateString(op.Path, lookup, true)
	if err := outbound.ValidateRelativePath(relPath); err != nil {
		return nil, err
	}
	fullURL := base + relPath

	var bodyReader io.Reader
	if op.Method != http.MethodGet && op.Body != nil {
		rendered := renderValue(op.Body, lookup)
		encoded, err := json.Marshal(rendered)
		if err != nil {
			return nil, err
		}
		bodyReader = bytes.NewReader(encoded)
	}
	method := op.Method
	if method == "" {
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, bodyReader)
	if err != nil {
		return nil, err
	}
	if bodyReader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("User-Agent", e.outbound.UserAgent())

	for k, v := range outbound.NormalizeHeaders(op.Headers, false) {
		req.Header.Set(k, outbound.InterpolateString(v, lookup, false))
	}
	for k, v := range outbound.NormalizeHeaders(in.Headers, true) {
		req.Header.Set(k, v)
	}
	if in.APIKey != "" {
		authHeader := m.AuthHeader
		if authHeader == "" {
			authHeader = "Authorization"
		}
		req.Header.Set(authHeader, m.AuthPrefix+in.APIKey)
	}

	client, err := e.outbound.Client(in.ProxyURL, in.Timeout)
	if err != nil {
		return nil, err
	}
	started := time.Now()
	resp, err := client.Do(req)
	latency := time.Since(started).Milliseconds()
	if err != nil {
		return nil, fmt.Errorf("上游请求失败: %w", err)
	}
	defer resp.Body.Close()

	rawBytes, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	var parsed map[string]any
	_ = json.Unmarshal(rawBytes, &parsed)

	res := &ExecuteResult{
		StatusCode: resp.StatusCode,
		RawBody:    parsed,
		RequestID:  resp.Header.Get("X-Request-Id"),
		LatencyMs:  latency,
	}
	if parsed != nil {
		res.TaskID = extractString(parsed, m.Extract.TaskIDPath)
		res.Status = strings.ToLower(extractString(parsed, m.Extract.StatusPath))
		res.Text = extractString(parsed, m.Extract.TextPath)
		res.ErrorMsg = extractString(parsed, m.Extract.ErrorPath)
		if p := extractString(parsed, m.Extract.ProgressPath); p != "" {
			res.Progress, _ = strconv.Atoi(strings.TrimSuffix(p, "%"))
		}
		for _, p := range m.Extract.MediaURLPaths {
			if u := extractString(parsed, p); u != "" {
				res.MediaURLs = append(res.MediaURLs, u)
			}
		}
	}
	if resp.StatusCode >= 400 && res.ErrorMsg == "" {
		res.ErrorMsg = fmt.Sprintf("上游 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(rawBytes[:min(len(rawBytes), 240)])))
	}
	return res, nil
}

func renderValue(v any, lookup func(string) string) any {
	switch cur := v.(type) {
	case string:
		return outbound.InterpolateString(cur, lookup, false)
	case map[string]any:
		out := make(map[string]any, len(cur))
		for k, val := range cur {
			out[k] = renderValue(val, lookup)
		}
		return out
	case []any:
		out := make([]any, len(cur))
		for i, val := range cur {
			out[i] = renderValue(val, lookup)
		}
		return out
	default:
		return v
	}
}

func extractString(root any, dotPath string) string {
	if strings.TrimSpace(dotPath) == "" {
		return ""
	}
	cur := root
	for _, part := range strings.Split(dotPath, ".") {
		switch node := cur.(type) {
		case map[string]any:
			cur = node[part]
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return ""
			}
			cur = node[idx]
		default:
			return ""
		}
	}
	switch v := cur.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(v)
	default:
		return ""
	}
}
