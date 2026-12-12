package paymenthuifu

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"huabutv/backend/extensions/paymentmeta"
)

func TestOverseasConfigAndNotificationOrigin(t *testing.T) {
	cfg, _ := paymentFixture(t)
	p := NewHuifuOverseasProvider(nil)
	cfg["httpProxy"] = "http://127.0.0.1:18888"
	cfg["notifyBaseUrl"] = "https://paynotify.example.com"
	if err := p.ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	raw := "https://main.example.com/api/payments/notify/" + ProviderHuifuOverseas + "/config-123"
	actual, err := p.notifyURL(cfg, raw)
	if err != nil || actual != "https://paynotify.example.com/api/payments/notify/"+ProviderHuifuOverseas+"/config-123" {
		t.Fatalf("notify=%s err=%v", actual, err)
	}
	for _, tc := range []struct{ key, value string }{
		{"deploymentMode", "unknown"}, {"httpProxy", ""}, {"httpProxy", "http://user:password@/bad"},
		{"notifyBaseUrl", "https://example.com/prefix"}, {"notifyBaseUrl", "https://example.com?x=1"},
		{"gateway", "https://example.com"}, {"gateway", "https://api.huifu.com:444"},
	} {
		old := cfg[tc.key]
		cfg[tc.key] = tc.value
		err := p.ValidateConfig(cfg)
		if err == nil || strings.Contains(err.Error(), "password") {
			t.Errorf("invalid/secret config accepted or exposed: %s %v", tc.key, err)
		}
		cfg[tc.key] = old
	}
	cfg["deploymentMode"] = domesticMode
	delete(cfg, "httpProxy")
	delete(cfg, "notifyBaseUrl")
	if err := p.ValidateConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if direct, err := p.notifyURL(cfg, raw); err != nil || direct != raw {
		t.Fatal("domestic mode rewrote notify URL")
	}
}

func TestOverseasAllPaymentOperationsUseConnectProxy(t *testing.T) {
	cfg, key := paymentFixture(t)
	var mu sync.Mutex
	connects := 0
	paths := map[string]int{}
	closed := false
	archive := billZIP(t, officialTradeCSV(t, nil))
	order := paymentmeta.MerchantOrderNo(ProviderHuifuOverseas, "0123456789abcdef0123456789abcdef", time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC))
	api := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet && r.Host == "file.cloudpnr.com" {
			mu.Lock()
			paths["bill-download"]++
			mu.Unlock()
			_, _ = w.Write(archive)
			return
		}
		var req struct {
			Data map[string]string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		mu.Lock()
		paths[r.URL.Path]++
		mu.Unlock()
		data := map[string]string{"resp_code": huifuSuccessCode, "huifu_id": "merchant", "trans_stat": "P", "trans_amt": "10.00", "org_req_date": "20261101", "org_req_seq_id": order}
		switch r.URL.Path {
		case huifuTradeBillPath:
			raw := `{"resp_code":"00000000","req_date":"` + req.Data["req_date"] + `","req_seq_id":"` + req.Data["req_seq_id"] + `","file_details":[{"huifu_id":"merchant","file_date":"20261107","bill_type":"TRADE_BILL","download_url":"https://file.cloudpnr.com/trade.zip"}]}`
			_, _ = w.Write(signedBillResponse(t, key, raw))
			return
		case huifuJspayPath:
			if req.Data["req_date"] != "20261101" {
				t.Error("refresh lost encoded request date")
			}
			if req.Data["notify_url"] != "https://notify.example.com/api/payments/notify/"+ProviderHuifuOverseas+"/original-config" {
				t.Error("notify config ID or origin lost")
			}
			data["qr_code"] = "https://qr.alipay.com/test"
		case huifuCloseQueryPath:
			if closed {
				data["trans_stat"] = "S"
			} else {
				data["resp_code"] = "23000001"
			}
		case huifuScanpayClosePath:
			closed = true
			data["resp_code"] = huifuProcessingCode
		}
		writeSigned(t, w, cfg, data)
	}))
	template := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"api.huifu.com", "file.cloudpnr.com"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	api.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	api.StartTLS()
	defer api.Close()
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodConnect || (r.Host != "api.huifu.com:443" && r.Host != "file.cloudpnr.com:443") {
			t.Error("unexpected proxy target")
			w.WriteHeader(403)
			return
		}
		upstream, err := net.DialTimeout("tcp", api.Listener.Addr().String(), time.Second)
		if err != nil {
			t.Error(err)
			w.WriteHeader(502)
			return
		}
		client, buffer, err := w.(http.Hijacker).Hijack()
		if err != nil {
			upstream.Close()
			t.Error(err)
			return
		}
		mu.Lock()
		connects++
		mu.Unlock()
		_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
		_ = buffer.Flush()
		go func() { _, _ = io.Copy(upstream, buffer); _ = upstream.Close() }()
		_, _ = io.Copy(client, upstream)
		_ = client.Close()
		_ = upstream.Close()
	}))
	defer proxy.Close()
	pool := x509.NewCertPool()
	cert, _ := x509.ParseCertificate(der)
	pool.AddCert(cert)
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool}}
	p := NewHuifuOverseasProvider(&http.Client{Transport: transport})
	p.now = func() time.Time { return time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC) }
	cfg["httpProxy"], cfg["notifyBaseUrl"] = proxy.URL, "https://notify.example.com"
	_, err = p.CreateOrder(context.Background(), cfg, CreateRequest{MerchantOrderNo: order, AmountFen: 1000, Currency: "CNY", NotifyURL: "https://main.example.com/api/payments/notify/" + ProviderHuifuOverseas + "/original-config"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.QueryOrder(context.Background(), cfg, QueryRequest{MerchantOrderNo: order}); err != nil {
		t.Fatal(err)
	}
	result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: order})
	if err != nil || !result.Closed || result.Paid {
		t.Fatalf("close=%+v err=%v", result, err)
	}
	p.now = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC) }
	rows, err := p.DownloadTradeBill(context.Background(), cfg, time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC))
	if err != nil || len(rows) != 1 {
		t.Fatalf("bill=%+v err=%v", rows, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if connects < 8 || paths[huifuJspayPath] != 1 || paths[huifuCloseQueryPath] != 2 || paths[huifuScanpayClosePath] != 1 || paths[huifuTradeBillPath] != 1 || paths["bill-download"] != 1 {
		t.Fatalf("connects=%d paths=%v", connects, paths)
	}
}

func TestOverseasProxyFailureAndRedirectNeverFallBack(t *testing.T) {
	cfg, _ := paymentFixture(t)
	p := NewHuifuOverseasProvider(nil)
	cfg["notifyBaseUrl"] = "https://notify.example.com"
	for _, redirect := range []bool{false, true} {
		calls := 0
		proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			calls++
			if redirect {
				w.Header().Set("Location", "https://example.com")
				w.WriteHeader(302)
			} else {
				w.WriteHeader(502)
			}
		}))
		cfg["httpProxy"] = proxy.URL
		_, err := p.QueryOrder(context.Background(), cfg, QueryRequest{MerchantOrderNo: "HF202611010123456789abcdef012345"})
		proxy.Close()
		if err == nil || calls != 1 {
			t.Fatalf("unexpected direct fallback or success: calls=%d err=%v", calls, err)
		}
	}
}
