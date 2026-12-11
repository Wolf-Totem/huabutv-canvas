package outbound

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/Wolf-Totem/huabutv-canvas/backend/internal/kernel"
)

const (
	DefaultUserAgentToken = "huabutv-canvas"
	maxProxyTransportPool = 64
)

// blockedPrefixes blocks CGNAT (includes Alibaba Cloud metadata 100.100.100.200),
// 0.0.0.0/8, benchmark/documentation/reserved IPv4 & IPv6 ranges in addition to Go's built-in checks.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("127.0.0.0/8"),
	netip.MustParsePrefix("169.254.0.0/16"),
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"),
	netip.MustParsePrefix("224.0.0.0/4"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("::/128"),
	netip.MustParsePrefix("::1/128"),
	netip.MustParsePrefix("fc00::/7"),
	netip.MustParsePrefix("fe80::/10"),
	netip.MustParsePrefix("ff00::/8"),
}

type Manager struct {
	allowedPrivate map[string]struct{}
	directTrans    *http.Transport

	mu          sync.Mutex
	proxyPool   map[string]*http.Transport
	proxyOrder  []string
	userAgentFn func() string
}

func NewManager(allowedPrivateHosts []string) *Manager {
	allowed := make(map[string]struct{}, len(allowedPrivateHosts))
	for _, h := range allowedPrivateHosts {
		if trimmed := strings.ToLower(strings.TrimSpace(h)); trimmed != "" {
			allowed[trimmed] = struct{}{}
		}
	}
	m := &Manager{
		allowedPrivate: allowed,
		proxyPool:      make(map[string]*http.Transport),
	}
	m.directTrans = m.newTransport(nil)
	return m
}

func (m *Manager) SetUserAgentResolver(fn func() string) {
	m.mu.Lock()
	m.userAgentFn = fn
	m.mu.Unlock()
}

func (m *Manager) UserAgent() string {
	m.mu.Lock()
	fn := m.userAgentFn
	m.mu.Unlock()
	if fn != nil {
		if ua := strings.TrimSpace(fn()); ua != "" {
			return ua
		}
	}
	return DefaultUserAgentToken + "/1.0"
}

func FormatUserAgent(brandSlug, brandName, homepageURL string) string {
	token := sanitizeUAToken(brandSlug)
	if token == "" {
		token = sanitizeUAToken(brandName)
	}
	if token == "" {
		token = DefaultUserAgentToken
	}
	base := token + "/1.0"
	if home := normalizeHomepage(homepageURL); home != "" {
		return fmt.Sprintf("%s (+%s)", base, home)
	}
	return base
}

func sanitizeUAToken(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	var b strings.Builder
	lastDash := false
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '_' || r == '-' {
			b.WriteRune(unicode.ToLower(r))
			lastDash = r == '-'
		} else if unicode.IsSpace(r) && !lastDash && b.Len() > 0 {
			b.WriteByte('-')
			lastDash = true
		}
	}
	return strings.Trim(b.String(), "-.")
}

func normalizeHomepage(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	parsed.User = nil
	parsed.RawQuery = ""
	parsed.Fragment = ""
	if parsed.Path == "/" {
		parsed.Path = ""
	}
	return strings.TrimRight(parsed.String(), "/")
}

func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return true
	}
	addr, ok := netip.AddrFromSlice(ip)
	if !ok {
		return true
	}
	addr = addr.Unmap()
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func (m *Manager) ValidateURL(ctx context.Context, rawURL string) (*url.URL, error) {
	parsed, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || parsed.Host == "" {
		return nil, kernel.BadRequest("invalid_url", "目标地址格式无效")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, kernel.BadRequest("invalid_url_scheme", "只允许 http 或 https 协议")
	}
	if parsed.User != nil {
		return nil, kernel.BadRequest("invalid_url_credentials", "不允许在地址中嵌入账号密码")
	}
	host := strings.ToLower(parsed.Hostname())
	if _, ok := m.allowedPrivate[host]; ok {
		return parsed, nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".internal") {
		return nil, kernel.BadRequest("blocked_private_host", "不允许访问本机或内网域名")
	}
	if ip := net.ParseIP(host); ip != nil {
		if IsBlockedIP(ip) {
			return nil, kernel.BadRequest("blocked_private_ip", "不允许访问内网、保留或云元数据地址")
		}
		return parsed, nil
	}
	ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil || len(ips) == 0 {
		return nil, kernel.BadRequest("dns_resolve_failed", "目标域名解析失败")
	}
	for _, addr := range ips {
		if IsBlockedIP(addr.IP) {
			return nil, kernel.BadRequest("blocked_private_ip", "目标域名解析到了受限制的内网或元数据地址")
		}
	}
	return parsed, nil
}

func (m *Manager) newTransport(proxyFn func(*http.Request) (*url.URL, error)) *http.Transport {
	dialer := &net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}
	return &http.Transport{
		Proxy:                 proxyFn,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          64,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ExpectContinueTimeout: 2 * time.Second,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			lowerHost := strings.ToLower(strings.TrimSpace(host))
			if _, allowed := m.allowedPrivate[lowerHost]; allowed {
				return dialer.DialContext(ctx, network, addr)
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, fmt.Errorf("DNS 解析失败: %s", host)
			}
			for _, ipAddr := range ips {
				if IsBlockedIP(ipAddr.IP) {
					return nil, kernel.BadRequest("blocked_private_ip", "拒绝连接内网或元数据 IP")
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
}

func (m *Manager) transportForProxy(proxyURL string) (*http.Transport, error) {
	trimmed := strings.TrimSpace(proxyURL)
	if trimmed == "" {
		return m.directTrans, nil
	}
	parsed, err := url.Parse(trimmed)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https" && parsed.Scheme != "socks5") {
		return nil, kernel.BadRequest("invalid_proxy_url", "代理地址格式无效，仅支持 http/https/socks5")
	}
	key := parsed.String()
	m.mu.Lock()
	defer m.mu.Unlock()
	if tr, ok := m.proxyPool[key]; ok {
		return tr, nil
	}
	tr := m.newTransport(http.ProxyURL(parsed))
	if len(m.proxyOrder) >= maxProxyTransportPool {
		oldest := m.proxyOrder[0]
		m.proxyOrder = m.proxyOrder[1:]
		if old, ok := m.proxyPool[oldest]; ok {
			old.CloseIdleConnections()
			delete(m.proxyPool, oldest)
		}
	}
	m.proxyPool[key] = tr
	m.proxyOrder = append(m.proxyOrder, key)
	return tr, nil
}

// Client returns an SSRF-protected HTTP client that strips auth headers on cross-origin redirects.
func (m *Manager) Client(proxyURL string, timeout time.Duration) (*http.Client, error) {
	tr, err := m.transportForProxy(proxyURL)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("重定向次数超过限制")
			}
			if _, err := m.ValidateURL(req.Context(), req.URL.String()); err != nil {
				return err
			}
			prev := via[len(via)-1].URL
			if !strings.EqualFold(prev.Scheme, req.URL.Scheme) || !strings.EqualFold(prev.Host, req.URL.Host) {
				req.Header.Del("Authorization")
				req.Header.Del("X-Api-Key")
				req.Header.Del("X-Goog-Api-Key")
				req.Header.Del("Cookie")
			}
			return nil
		},
	}, nil
}

// NewInternalClient creates an HTTP client strictly for Docker/local sidecar calls with Proxy disabled.
func NewInternalClient(timeout time.Duration) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			MaxIdleConns:          32,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       60 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ExpectContinueTimeout: 2 * time.Second,
		},
	}
}

// NormalizeHeaders filters dangerous hop-by-hop and spoofing headers.
func NormalizeHeaders(in map[string]string, allowUserAgent bool) map[string]string {
	out := make(map[string]string)
	blocked := map[string]bool{
		"host":                true,
		"content-length":      true,
		"transfer-encoding":   true,
		"connection":          true,
		"cookie":              true,
		"proxy-authorization": true,
		"x-forwarded-for":     true,
		"x-forwarded-host":    true,
		"x-forwarded-proto":   true,
		"x-real-ip":           true,
	}
	for k, v := range in {
		name := strings.TrimSpace(k)
		if name == "" || strings.ContainsAny(name, "\r\n: ") {
			continue
		}
		lower := strings.ToLower(name)
		if blocked[lower] || (!allowUserAgent && lower == "user-agent") {
			continue
		}
		val := strings.TrimSpace(v)
		if strings.ContainsAny(val, "\r\n") {
			continue
		}
		out[name] = val
	}
	return out
}

// InterpolateString performs a single-pass non-recursive {{key}} substitution (immune to infinite loops).
func InterpolateString(tmpl string, lookup func(key string) string, escapePath bool) string {
	var b strings.Builder
	b.Grow(len(tmpl) + 32)
	cursor := 0
	for cursor < len(tmpl) {
		relStart := strings.Index(tmpl[cursor:], "{{")
		if relStart < 0 {
			b.WriteString(tmpl[cursor:])
			break
		}
		start := cursor + relStart
		b.WriteString(tmpl[cursor:start])
		relEnd := strings.Index(tmpl[start+2:], "}}")
		if relEnd < 0 {
			b.WriteString(tmpl[start:])
			break
		}
		end := start + 2 + relEnd
		key := strings.TrimSpace(tmpl[start+2 : end])
		val := ""
		if lookup != nil {
			val = lookup(key)
		}
		if escapePath {
			val = url.PathEscape(val)
		}
		b.WriteString(val)
		cursor = end + 2
	}
	return b.String()
}

// ValidateRelativePath rejects path traversal, scheme/host injection, query and fragment tampering.
func ValidateRelativePath(p string) error {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" || !strings.HasPrefix(trimmed, "/") || strings.HasPrefix(trimmed, "//") {
		return kernel.BadRequest("invalid_protocol_path", "协议相对路径必须以单个 / 开头")
	}
	if strings.ContainsAny(trimmed, "\\?#\r\n") {
		return kernel.BadRequest("invalid_protocol_path", "协议路径包含非法字符")
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return kernel.BadRequest("invalid_protocol_path", "协议路径禁止包含 .. 路径穿越")
		}
	}
	return nil
}
