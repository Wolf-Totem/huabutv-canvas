package paymenthuifu

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func paymentFixture(t *testing.T) (Config, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return Config{"sysId": "sys", "productId": "product", "huifuId": "merchant", "gateway": "https://api.huifu.com",
		"merchantPrivateKey": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		"huifuPublicKey":     string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))}, key
}

func writeSigned(t *testing.T, w http.ResponseWriter, cfg Config, data map[string]string) {
	t.Helper()
	body, err := huifuSignedPayload(cfg, data)
	if err != nil {
		t.Error(err)
		w.WriteHeader(500)
		return
	}
	_, _ = w.Write(body)
}

func TestClosingQueryUsesDedicatedEndpointAndOriginalDate(t *testing.T) {
	for _, tc := range []struct {
		name, state, code, orgState string
		closed, paid                bool
	}{
		{"confirmed", "S", huifuSuccessCode, "P", true, false},
		{"pending", "P", huifuSuccessCode, "P", false, false},
		{"failed", "F", huifuSuccessCode, "P", false, false},
		{"processing code is not terminal", "S", huifuProcessingCode, "P", false, false},
		{"paid takes priority", "F", huifuSuccessCode, "S", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg, _ := paymentFixture(t)
			paymentCalls, closeQueries := 0, 0
			original := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Data map[string]string `json:"data"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if req.Data["org_req_date"] != "20261101" {
					t.Errorf("lost original date: %v", req.Data)
				}
				data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "10.00", "huifu_id": "merchant", "org_req_date": "20261101", "org_req_seq_id": "order"}
				switch r.URL.Path {
				case huifuScanpayQueryPath:
					paymentCalls++
					if paymentCalls > 1 && tc.paid {
						data["trans_stat"] = "S"
					}
				case huifuCloseQueryPath:
					closeQueries++
					if req.Data["req_seq_id"] == "" || req.Data["req_date"] != "20261105" {
						t.Errorf("missing closequery identifiers: %v", req.Data)
					}
					data["resp_code"], data["trans_stat"], data["org_trans_stat"] = tc.code, tc.state, tc.orgState
					delete(data, "trans_amt")
				default:
					t.Errorf("unexpected mutation: %s", r.URL.Path)
				}
				writeSigned(t, w, cfg, data)
			}))
			defer server.Close()
			p := NewHuifuJspayProvider(server.Client())
			p.baseURL = server.URL
			p.now = func() time.Time { return time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC) }
			result, err := p.QueryOrder(context.Background(), cfg, QueryRequest{MerchantOrderNo: "order", CreatedAt: original, Closing: true})
			if err != nil || result.Closed != tc.closed || result.Paid != tc.paid || closeQueries != 1 {
				t.Fatalf("result=%+v err=%v closequeries=%d", result, err, closeQueries)
			}
			if tc.paid && result.AmountFen != 1000 {
				t.Fatal("paid evidence lost its amount")
			}
		})
	}
}

func TestClosePendingIsQueriedBeforeAnyRepeatedClose(t *testing.T) {
	for _, missingCode := range []string{"23000001", "90000000"} {
		t.Run(missingCode, func(t *testing.T) {
			cfg, _ := paymentFixture(t)
			closes, checks := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "10.00"}
				switch r.URL.Path {
				case huifuCloseQueryPath:
					checks++
					if checks == 1 {
						data["resp_code"] = missingCode
						data["resp_desc"] = "业务执行失败[交易不存在]"
					} else if checks >= 3 {
						data["trans_stat"] = "S"
					}
				case huifuScanpayClosePath:
					closes++
					data["resp_code"] = huifuProcessingCode
				}
				writeSigned(t, w, cfg, data)
			}))
			defer server.Close()
			p := NewHuifuJspayProvider(server.Client())
			p.baseURL = server.URL
			first, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
			if err != nil || first.Closed || first.ProviderStatus != "CLOSE_PENDING" {
				t.Fatalf("first=%+v err=%v", first, err)
			}
			second, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
			if err != nil || !second.Closed || closes != 1 || checks != 3 {
				t.Fatalf("second=%+v err=%v closes=%d checks=%d", second, err, closes, checks)
			}
		})
	}
}

func TestEmptyCloseStateSubmitsCloseInsteadOfWaitingForever(t *testing.T) {
	for _, overseas := range []bool{false, true} {
		cfg, _ := paymentFixture(t)
		closes := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "499.00", "huifu_id": "merchant"}
			switch r.URL.Path {
			case huifuCloseQueryPath:
				data["trans_stat"], data["org_trans_stat"] = "", "P"
			case huifuScanpayClosePath:
				closes++
				data["trans_stat"] = "S"
			}
			writeSigned(t, w, cfg, data)
		}))
		p := NewHuifuJspayProvider(server.Client())
		if overseas {
			p = NewHuifuOverseasProvider(server.Client())
			cfg["deploymentMode"] = domesticMode
		}
		p.baseURL = server.URL
		result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
		server.Close()
		if err != nil || !result.Closed || result.Paid || closes != 1 {
			t.Fatalf("overseas=%v result=%+v closes=%d err=%v", overseas, result, closes, err)
		}
	}
}

func TestUnknownCloseStateAndOriginalStateDoNotSubmitClose(t *testing.T) {
	for _, tc := range []struct{ original, closure string }{{"P", "UNKNOWN"}, {"UNKNOWN", ""}, {"F", ""}} {
		cfg, _ := paymentFixture(t)
		closes := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": tc.original, "trans_amt": "499.00"}
			if r.URL.Path == huifuCloseQueryPath {
				data["trans_stat"] = tc.closure
			}
			if r.URL.Path == huifuScanpayClosePath {
				closes++
			}
			writeSigned(t, w, cfg, data)
		}))
		p := NewHuifuJspayProvider(server.Client())
		p.baseURL = server.URL
		result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
		server.Close()
		if err == nil || result.Closed || closes != 0 {
			t.Fatalf("states=%+v result=%+v closes=%d err=%v", tc, result, closes, err)
		}
	}
}

func TestMissingTransactionOrEndpointCannotCloseAnOrder(t *testing.T) {
	for _, endpoint404 := range []bool{false, true} {
		cfg, _ := paymentFixture(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if endpoint404 {
				w.WriteHeader(404)
				return
			}
			writeSigned(t, w, cfg, map[string]string{"resp_code": "23000001"})
		}))
		p := NewHuifuJspayProvider(server.Client())
		p.baseURL = server.URL
		result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
		server.Close()
		if err == nil || result.Closed || errors.Is(err, ErrOrderNotFound) {
			t.Fatalf("unsafe missing evidence result=%+v err=%v", result, err)
		}
	}
}

func TestHuifuResponsesRequireSignatureAndMatchingOrder(t *testing.T) {
	cfg, _ := paymentFixture(t)
	if _, err := huifuParseAndVerifyResponse(cfg, []byte(`{"data":{"resp_code":"00000000","trans_stat":"S"}}`)); err == nil {
		t.Fatal("unsigned terminal result accepted")
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeSigned(t, w, cfg, map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "S", "req_seq_id": "someone-else", "trans_amt": "10.00"})
	}))
	defer server.Close()
	p := NewHuifuJspayProvider(server.Client())
	p.baseURL = server.URL
	if _, err := p.QueryOrder(context.Background(), cfg, QueryRequest{MerchantOrderNo: "order"}); err == nil {
		t.Fatal("another order's result accepted")
	}
}

func TestCloseResponsesRejectWrongIdentifiersAndSignature(t *testing.T) {
	for _, endpoint := range []string{huifuCloseQueryPath, huifuScanpayClosePath} {
		for _, field := range []string{"huifu_id", "org_req_seq_id", "org_req_date", "req_seq_id", "req_date", "sign"} {
			t.Run(endpoint+"/"+field, func(t *testing.T) {
				cfg, _ := paymentFixture(t)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "10.00"}
					if r.URL.Path == huifuCloseQueryPath && endpoint == huifuScanpayClosePath {
						data["resp_code"] = "23000001"
					}
					if r.URL.Path == endpoint {
						data["trans_stat"] = "S"
						if field != "sign" {
							data[field] = "wrong"
						}
						if field == "sign" {
							_, _ = w.Write([]byte(`{"data":{"resp_code":"00000000","trans_stat":"S"},"sign":"bad"}`))
							return
						}
					}
					writeSigned(t, w, cfg, data)
				}))
				defer server.Close()
				p := NewHuifuJspayProvider(server.Client())
				p.baseURL = server.URL
				result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
				if err == nil || result.Closed || result.Paid {
					t.Fatalf("untrusted closure accepted: %+v %v", result, err)
				}
			})
		}
	}
}
