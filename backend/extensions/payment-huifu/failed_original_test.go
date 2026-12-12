package paymenthuifu

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSignedFailedOriginalIsTerminalWithoutRepeatingClose(t *testing.T) {
	for _, action := range []string{"query", "close"} {
		for _, variant := range []string{"complete", "pending", "no_end", "no_trade", "no_amount", "wrong_order", "wrong_merchant", "bad_signature", "conflicting_paid"} {
			t.Run(action+"/"+variant, func(t *testing.T) {
				cfg, _ := paymentFixture(t)
				otherCalls := 0
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != huifuScanpayQueryPath {
						otherCalls++
						writeSigned(t, w, cfg, map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "F", "org_trans_stat": "F"})
						return
					}
					data := map[string]string{"resp_code": huifuSuccessCode, "trans_stat": "F", "huifu_id": "merchant", "org_req_seq_id": "order", "org_req_date": "20261101", "trans_amt": "10.00", "org_hf_seq_id": "hf", "end_time": "20261102012426"}
					switch variant {
					case "pending":
						data["trans_stat"] = "P"
					case "no_end":
						delete(data, "end_time")
					case "no_trade":
						delete(data, "org_hf_seq_id")
					case "no_amount":
						delete(data, "trans_amt")
					case "wrong_order":
						data["org_req_seq_id"] = "other"
					case "wrong_merchant":
						data["huifu_id"] = "other"
					case "conflicting_paid":
						data["order_stat"] = "1"
					}
					body, _ := huifuSignedPayload(cfg, data)
					if variant == "bad_signature" {
						var value map[string]any
						json.Unmarshal(body, &value)
						value["data"].(map[string]any)["end_time"] = "20261102012427"
						body, _ = json.Marshal(value)
					}
					w.Write(body)
				}))
				defer server.Close()
				p := NewHuifuJspayProvider(server.Client())
				p.baseURL = server.URL
				created := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
				var result Result
				var err error
				if action == "query" {
					result, err = p.QueryOrder(context.Background(), cfg, QueryRequest{MerchantOrderNo: "order", CreatedAt: created, Closing: true})
				} else {
					result, err = p.CloseOrder(context.Background(), cfg, CloseRequest{MerchantOrderNo: "order", CreatedAt: created})
				}
				if variant == "complete" {
					if err != nil || !result.Closed || result.Paid || result.ProviderStatus != "PAYMENT_FAILED_FINAL" || otherCalls != 0 {
						t.Fatalf("result=%+v err=%v other=%d", result, err, otherCalls)
					}
				} else if result.Closed {
					t.Fatalf("incomplete/conflicting evidence closed: %+v", result)
				}
				if (variant == "wrong_order" || variant == "wrong_merchant" || variant == "bad_signature") && err == nil {
					t.Fatal("untrusted evidence accepted")
				}
				if variant == "conflicting_paid" && !result.Paid {
					t.Fatal("payment did not take priority")
				}
			})
		}
	}
}
