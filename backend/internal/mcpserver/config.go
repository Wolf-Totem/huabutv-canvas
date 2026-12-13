package mcpserver

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	CreditScale              int64 = 1_000_000
	mcpTicketSignatureDomain       = "huabu-mcp-ticket-v1\n"
	mcpSessionCookieName           = "huabu_mcp_session"
)

type Config struct {
	ListenAddr            string
	PublicBaseURL         string // e.g. https://your-domain.example/mcp-service
	MainSitePublicURL     string // e.g. https://your-domain.example
	BackendInternalURL    string // e.g. http://backend:8080
	BridgeSecret          string // shared with backend CANVAS_MCP_BRIDGE_SECRET (>=24 chars)
	SessionSecret         string // defaults to derived key from BridgeSecret
	DataDir               string // e.g. /data
	BrandName             string // defaults to 画布APP
	DefaultDailyCredits   int64  // default per-token daily cap in credits (0 = unlimited)
	DefaultRequestsPerMin int    // default per-token RPM limit
	SessionTTL            time.Duration
	OAuthAccessTokenTTL   time.Duration
	OAuthAuthCodeTTL      time.Duration
	SecureCookie          bool
}

func LoadConfigFromEnv() (Config, error) {
	cfg := Config{
		ListenAddr:            defaultStr(os.Getenv("MCP_LISTEN_ADDR"), ":8095"),
		PublicBaseURL:         strings.TrimRight(strings.TrimSpace(os.Getenv("MCP_PUBLIC_BASE_URL")), "/"),
		MainSitePublicURL:     strings.TrimRight(strings.TrimSpace(os.Getenv("MCP_MAIN_SITE_PUBLIC_URL")), "/"),
		BackendInternalURL:    strings.TrimRight(strings.TrimSpace(os.Getenv("MCP_BACKEND_INTERNAL_URL")), "/"),
		BridgeSecret:          strings.TrimSpace(os.Getenv("MCP_BRIDGE_SECRET")),
		SessionSecret:         strings.TrimSpace(os.Getenv("MCP_SESSION_SECRET")),
		DataDir:               defaultStr(os.Getenv("MCP_DATA_DIR"), "./.local/huabu-mcp-data"),
		BrandName:             defaultStr(os.Getenv("MCP_BRAND_NAME"), "画布APP"),
		DefaultDailyCredits:   parseInt64Env("MCP_DEFAULT_DAILY_CREDITS", 200),
		DefaultRequestsPerMin: int(parseInt64Env("MCP_DEFAULT_RPM_LIMIT", 10)),
		SessionTTL:            24 * time.Hour,
		OAuthAccessTokenTTL:   30 * 24 * time.Hour,
		OAuthAuthCodeTTL:      5 * time.Minute,
	}
	if cfg.BridgeSecret == "" {
		cfg.BridgeSecret = strings.TrimSpace(os.Getenv("CANVAS_MCP_BRIDGE_SECRET"))
	}
	if cfg.PublicBaseURL == "" {
		cfg.PublicBaseURL = "http://127.0.0.1:8095"
	}
	if cfg.MainSitePublicURL == "" {
		cfg.MainSitePublicURL = "http://127.0.0.1:3000"
	}
	if cfg.BackendInternalURL == "" {
		cfg.BackendInternalURL = "http://backend:8080"
	}
	cfg.SecureCookie = strings.HasPrefix(strings.ToLower(cfg.PublicBaseURL), "https://")
	if v := strings.TrimSpace(os.Getenv("MCP_SECURE_COOKIE")); v != "" {
		cfg.SecureCookie = v == "true" || v == "1"
	}
	return cfg, cfg.Validate()
}

func (c *Config) Validate() error {
	if len(strings.TrimSpace(c.BridgeSecret)) < 24 {
		return errors.New("MCP_BRIDGE_SECRET 必填且长度不能少于 24 位")
	}
	if c.SessionSecret == "" {
		mac := hmac.New(sha256.New, []byte(c.BridgeSecret))
		mac.Write([]byte("huabu-mcp-session-key-v1"))
		c.SessionSecret = base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	}
	for label, raw := range map[string]string{
		"MCP_PUBLIC_BASE_URL":      c.PublicBaseURL,
		"MCP_MAIN_SITE_PUBLIC_URL": c.MainSitePublicURL,
		"MCP_BACKEND_INTERNAL_URL": c.BackendInternalURL,
	} {
		u, err := url.Parse(raw)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return fmt.Errorf("%s 格式无效: %q", label, raw)
		}
	}
	if strings.TrimSpace(c.DataDir) == "" {
		return errors.New("MCP_DATA_DIR 不能为空")
	}
	if c.DefaultRequestsPerMin <= 0 {
		c.DefaultRequestsPerMin = 10
	}
	if c.DefaultDailyCredits < 0 {
		c.DefaultDailyCredits = 0
	}
	if c.SessionTTL <= 0 {
		c.SessionTTL = 24 * time.Hour
	}
	if c.OAuthAccessTokenTTL <= 0 {
		c.OAuthAccessTokenTTL = 30 * 24 * time.Hour
	}
	if c.OAuthAuthCodeTTL <= 0 {
		c.OAuthAuthCodeTTL = 5 * time.Minute
	}
	if strings.TrimSpace(c.BrandName) == "" {
		c.BrandName = "画布APP"
	}
	return nil
}

func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "huabu-mcp.db")
}

// PublicPathPrefix returns any sub-path prefix configured in PublicBaseURL (e.g. "/mcp-service"),
// or "" when mounted at the origin root (e.g. "https://mcp.huabu.app").
func (c Config) PublicPathPrefix() string {
	u, err := url.Parse(strings.TrimSpace(c.PublicBaseURL))
	if err != nil {
		return ""
	}
	return strings.TrimRight(u.Path, "/")
}

type TicketPayload struct {
	UserID      string `json:"uid"`
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	ExpiresAt   int64  `json:"exp"`
	Nonce       string `json:"nonce"`
}

func VerifyBridgeTicket(ticket, secret string, now time.Time) (*TicketPayload, error) {
	parts := strings.Split(strings.TrimSpace(ticket), ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, errors.New("登录票据格式无效")
	}
	mac := hmac.New(sha256.New, []byte(strings.TrimSpace(secret)))
	mac.Write([]byte(mcpTicketSignatureDomain))
	mac.Write([]byte(parts[0]))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[1]), []byte(expectedSig)) {
		return nil, errors.New("登录票据签名无效")
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("登录票据内容损坏")
	}
	var payload TicketPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, errors.New("登录票据解析失败")
	}
	if strings.TrimSpace(payload.UserID) == "" || strings.TrimSpace(payload.Nonce) == "" {
		return nil, errors.New("登录票据缺少身份信息")
	}
	if now.UTC().Unix() > payload.ExpiresAt {
		return nil, errors.New("登录票据已过期，请重新登录")
	}
	return &payload, nil
}

func defaultStr(v, fallback string) string {
	if s := strings.TrimSpace(v); s != "" {
		return s
	}
	return fallback
}

func parseInt64Env(key string, fallback int64) int64 {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return fallback
	}
	return v
}

func FormatCredits(micro int64) string {
	neg := micro < 0
	if neg {
		micro = -micro
	}
	whole := micro / CreditScale
	frac := micro % CreditScale
	if frac == 0 {
		if neg {
			return fmt.Sprintf("-%d", whole)
		}
		return fmt.Sprintf("%d", whole)
	}
	fracStr := strings.TrimRight(fmt.Sprintf("%06d", frac), "0")
	if neg {
		return fmt.Sprintf("-%d.%s", whole, fracStr)
	}
	return fmt.Sprintf("%d.%s", whole, fracStr)
}
