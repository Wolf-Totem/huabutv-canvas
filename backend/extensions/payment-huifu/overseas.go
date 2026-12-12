package paymenthuifu

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const overseasMode = "海外中转"
const domesticMode = "国内直连"

func NewHuifuOverseasProvider(client *http.Client) *HuifuJspayProvider {
	p := newHuifuJspayProvider(client, huifuJspayChannel{
		tradeType: huifuTradeTypeAlipayNative, name: "支付宝（汇付海外）",
		providerID: ProviderHuifuOverseas, pluginID: PluginHuifuOverseas, version: "1.0.2",
	})
	p.overseas = true
	return p
}

func (p *HuifuJspayProvider) deploymentMode(config Config) string {
	if !p.overseas {
		return domesticMode
	}
	if mode := strings.TrimSpace(config["deploymentMode"]); mode != "" {
		return mode
	}
	return overseasMode
}

func deploymentOrigin(value string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, errors.New("国内通知地址必须是无路径、无账号和查询参数的 http(s) 根地址")
	}
	return u, nil
}

func proxyURL(value string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(value))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		// Do not include the parsed URL: it may contain proxy credentials.
		return nil, errors.New("国内代理地址必须是有效的 http(s) 代理根地址")
	}
	return u, nil
}

func (p *HuifuJspayProvider) validateDeployment(config Config) error {
	mode := p.deploymentMode(config)
	if mode == domesticMode {
		return nil
	}
	if mode != overseasMode {
		return errors.New("使用场景只能选择海外中转或国内直连")
	}
	if _, err := proxyURL(config["httpProxy"]); err != nil {
		return err
	}
	if _, err := deploymentOrigin(config["notifyBaseUrl"]); err != nil {
		return err
	}
	gateway, err := huifuGatewayOrigin(config)
	if err != nil {
		return err
	}
	u, _ := url.Parse(gateway)
	if (u.Hostname() != "api.huifu.com" && u.Hostname() != "spin-test.cloudpnr.com") || (u.Port() != "" && u.Port() != "443") {
		return errors.New("海外中转仅允许汇付官方生产或沙盒 HTTPS 网关")
	}
	return nil
}

func (p *HuifuJspayProvider) notifyURL(config Config, raw string) (string, error) {
	if err := huifuValidateNotifyURL(raw); err != nil {
		return "", err
	}
	if p.deploymentMode(config) != overseasMode {
		return raw, nil
	}
	u, err := url.Parse(raw)
	if err != nil || !strings.HasPrefix(u.Path, "/api/payments/notify/"+p.Descriptor().ID+"/") || u.Fragment != "" || u.User != nil {
		return "", errors.New("海外通知必须保留影策渠道与配置版本路径")
	}
	domestic, err := deploymentOrigin(config["notifyBaseUrl"])
	if err != nil {
		return "", err
	}
	u.Scheme, u.Host = domestic.Scheme, domestic.Host
	return u.String(), nil
}

func (p *HuifuJspayProvider) httpClient(config Config) (*http.Client, func(), error) {
	if p.deploymentMode(config) != overseasMode {
		return p.client, func() {}, nil
	}
	proxy, err := proxyURL(config["httpProxy"])
	if err != nil {
		return nil, nil, err
	}
	base := p.client.Transport
	if base == nil {
		base = http.DefaultTransport
	}
	transport, ok := base.(*http.Transport)
	if !ok {
		return nil, nil, errors.New("海外汇付客户端需要标准 HTTP transport")
	}
	transport = transport.Clone()
	transport.Proxy = http.ProxyURL(proxy)
	if transport.TLSClientConfig != nil {
		transport.TLSClientConfig = transport.TLSClientConfig.Clone()
		transport.TLSClientConfig.InsecureSkipVerify = false
	}
	transport.ResponseHeaderTimeout = 10 * time.Second
	transport.TLSHandshakeTimeout = 5 * time.Second
	client := *p.client
	client.Transport = transport
	if client.Timeout <= 0 || client.Timeout > 12*time.Second {
		client.Timeout = 12 * time.Second
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return errors.New("汇付支付接口不允许 HTTP 重定向")
	}
	return &client, transport.CloseIdleConnections, nil
}
