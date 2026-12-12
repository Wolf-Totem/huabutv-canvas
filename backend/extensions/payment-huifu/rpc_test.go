package paymenthuifu

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	plugins "huabutv/backend/payment-plugins"
)

func TestAlipayDescriptorsUseNativeBrandContract(t *testing.T) {
	for _, test := range []struct {
		folder   string
		provider *HuifuJspayProvider
	}{
		{"plugin", NewHuifuJspayProvider(nil)},
		{"plugin-overseas", NewHuifuOverseasProvider(nil)},
	} {
		t.Run(test.folder, func(t *testing.T) {
			data, err := os.ReadFile(test.folder + "/manifest.json")
			if err != nil {
				t.Fatal(err)
			}
			var manifest struct {
				Version     string `json:"version"`
				Contributes struct {
					PaymentProviders []struct {
						ID   string `json:"id"`
						Icon string `json:"icon"`
					} `json:"paymentProviders"`
				} `json:"contributes"`
			}
			if err := json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
			descriptor := test.provider.Descriptor()
			if len(manifest.Contributes.PaymentProviders) != 1 {
				t.Fatal("expected one native payment provider")
			}
			contribution := manifest.Contributes.PaymentProviders[0]
			if descriptor.PluginVersion != manifest.Version || descriptor.ID != contribution.ID || descriptor.Icon != "brand:alipay" || contribution.Icon != descriptor.Icon {
				t.Fatalf("descriptor and package brand contract differ: %+v %+v", descriptor, contribution)
			}
		})
	}
}

func TestClosingMetadataSurvivesRPC(t *testing.T) {
	config, _ := paymentFixture(t)
	queries := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Data map[string]string `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.Data["org_req_date"] != "20261101" {
			t.Error("RPC lost legacy creation date")
		}
		data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "10.00"}
		if r.URL.Path == huifuCloseQueryPath {
			queries++
			data["trans_stat"] = "S"
		}
		writeSigned(t, w, config, data)
	}))
	defer server.Close()
	p := NewHuifuJspayProvider(server.Client())
	p.baseURL = server.URL
	p.now = func() time.Time { return time.Date(2026, 11, 5, 12, 0, 0, 0, time.UTC) }
	request, err := json.Marshal(map[string]any{
		"version": "yingce.payment/v1", "operation": "query_order", "config": config,
		"request": map[string]any{"MerchantOrderNo": "legacy-order", "createdAt": "2026-11-01T12:00:00Z", "closing": true},
	})
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	if err := plugins.RunRPC(p, bytes.NewReader(request), &output); err != nil {
		t.Fatal(err)
	}
	var response struct {
		OK   bool   `json:"ok"`
		Data Result `json:"data"`
	}
	if err := json.Unmarshal(output.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if !response.OK || !response.Data.Closed || queries != 1 {
		t.Fatalf("RPC lost closure: %s", output.String())
	}
}

func TestEmptyClosureRecoverySurvivesBothPluginRPCs(t *testing.T) {
	for _, overseas := range []bool{false, true} {
		cfg, _ := paymentFixture(t)
		cfg["deploymentMode"] = domesticMode
		closes := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Data map[string]string `json:"data"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Data["org_req_date"] != "20261101" {
				t.Error("RPC lost original date")
			}
			data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "P", "trans_amt": "499.00"}
			if r.URL.Path == huifuCloseQueryPath {
				data["trans_stat"] = ""
				data["org_trans_stat"] = "P"
			}
			if r.URL.Path == huifuScanpayClosePath {
				closes++
				data["trans_stat"] = "S"
			}
			writeSigned(t, w, cfg, data)
		}))
		p := NewHuifuJspayProvider(server.Client())
		if overseas {
			p = NewHuifuOverseasProvider(server.Client())
		}
		p.baseURL = server.URL
		p.now = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC) }
		request, _ := json.Marshal(map[string]any{"version": "yingce.payment/v1", "operation": "close_order", "config": cfg, "request": map[string]any{"MerchantOrderNo": "legacy", "createdAt": "2026-11-01T12:00:00Z"}})
		var out bytes.Buffer
		err := plugins.RunRPC(p, bytes.NewReader(request), &out)
		server.Close()
		var response struct {
			OK   bool   `json:"ok"`
			Data Result `json:"data"`
		}
		decodeErr := json.Unmarshal(out.Bytes(), &response)
		if err != nil || decodeErr != nil || !response.OK || !response.Data.Closed || response.Data.Paid || closes != 1 {
			t.Fatalf("overseas=%v response=%s err=%v", overseas, out.String(), err)
		}
	}
}
