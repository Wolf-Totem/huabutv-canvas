package paymenthuifu

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNativeCloseResultsAndSignature(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	public, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	cfg := Config{"sysId": "sys", "productId": "product", "huifuId": "merchant", "gateway": "https://api.huifu.com", "merchantPrivateKey": string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})), "huifuPublicKey": string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: public}))}
	for _, tc := range []struct {
		name, code, desc, closeStat, transStat string
		paid, closed, wantErr, badSign         bool
	}{
		{name: "pre-scan rejection", code: "90000000", desc: "业务执行失败[交易不存在]"},
		{name: "concurrent close", code: "90000000", desc: "业务执行失败[重复并发交易]"},
		{name: "other rejection", code: "90000000", desc: "业务执行失败[权限不足]", wantErr: true},
		{name: "undocumented close_stat is not proof", code: huifuSuccessCode, closeStat: "S"},
		{name: "official trans_stat", code: huifuSuccessCode, transStat: "S", closed: true},
		{name: "processing", code: huifuProcessingCode, transStat: "P"},
		{name: "paid during close", code: huifuSuccessCode, paid: true},
		{name: "invalid signature", code: huifuSuccessCode, closeStat: "S", badSign: true, wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			queries, closes := 0, 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "org_req_seq_id": "order", "org_req_date": "20261101", "trans_amt": "10.00", "org_hf_seq_id": "hf"}
				if r.URL.Path == huifuScanpayQueryPath {
					queries++
					if queries > 1 && tc.paid {
						data["trans_stat"] = "S"
					}
				}
				if r.URL.Path == huifuCloseQueryPath {
					data["resp_code"] = "23000001"
				}
				if r.URL.Path == huifuScanpayClosePath {
					closes++
					data["resp_code"] = tc.code
					data["resp_desc"] = tc.desc
					data["trans_stat"] = tc.transStat
					data["close_stat"] = tc.closeStat
					if tc.paid {
						data["org_trans_stat"] = "S"
					}
				}
				payload, err := huifuSignedPayload(cfg, data)
				if err != nil {
					t.Error(err)
					return
				}
				if tc.badSign && r.URL.Path == huifuScanpayClosePath {
					var e map[string]any
					_ = json.Unmarshal(payload, &e)
					e["data"].(map[string]any)["close_stat"] = "F"
					payload, _ = json.Marshal(e)
				}
				_, _ = w.Write(payload)
			}))
			defer server.Close()
			p := NewHuifuJspayProvider(server.Client())
			p.baseURL = server.URL
			p.now = func() time.Time { return time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC) }
			result, err := p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order"})
			if (err != nil) != tc.wantErr {
				t.Fatalf("unexpected error: %v", err)
			}
			if err == nil && (result.Paid != tc.paid || result.Closed != tc.closed) {
				t.Fatalf("result=%+v", result)
			}
			if closes != 1 {
				t.Fatalf("close requests=%d", closes)
			}
			if tc.name == "pre-scan rejection" && (queries != 1 || result.ProviderStatus != "CLOSE_PENDING") {
				t.Fatalf("query evidence lost: %+v", result)
			}
		})
	}
}

func TestCloseSequenceUniqueAcrossSameSecondRetries(t *testing.T) {
	seen := map[string]bool{}
	now := time.Now()
	for i := 0; i < 100; i++ {
		seq := huifuNewSeq("C", "order", now)
		if seen[seq] || len(seq) > huifuSeqLimit {
			t.Fatal("duplicate or oversized close sequence")
		}
		seen[seq] = true
	}
}
