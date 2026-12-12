package paymenthuifu

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/rsa"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/text/encoding/simplifiedchinese"
)

type billRoundTripper func(*http.Request) (*http.Response, error)

func (f billRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func officialTradeCSV(t *testing.T, change func([]string, []string)) []byte {
	t.Helper()
	header := []string{"商户号", "汇付订单号", "请求流水号", "外部订单号", "交易类型", "交易方式", "交易金额", "交易状态", "交易日期", "交易完成时间", "支付完成时间"}
	row := []string{"merchant", "hf-trade", "order", "", "消费", "支付宝正扫", "499.00", "成功", "20261106", "2026/11/6 16:28:37", ""}
	if change != nil {
		change(header, row)
	}
	var out bytes.Buffer
	w := csv.NewWriter(&out)
	if err := w.WriteAll([][]string{header, row}); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func billZIP(t *testing.T, contents ...[]byte) []byte {
	t.Helper()
	var out bytes.Buffer
	w := zip.NewWriter(&out)
	for _, content := range contents {
		file, err := w.Create("20261107_merchant_order_1.csv")
		if err != nil {
			t.Fatal(err)
		}
		if _, err = file.Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func signedBillResponse(t *testing.T, key *rsa.PrivateKey, raw string) []byte {
	t.Helper()
	sign, err := rsaSHA256Sign(key, []byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]any{"sign": sign, "data": json.RawMessage(raw)})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestDownloadHuifuTradeBillUsesOfficialDateSignatureAndCSV(t *testing.T) {
	for _, gbk := range []bool{false, true} {
		cfg, key := paymentFixture(t)
		csvData := officialTradeCSV(t, nil)
		if gbk {
			var err error
			csvData, err = simplifiedchinese.GB18030.NewEncoder().Bytes(csvData)
			if err != nil {
				t.Fatal(err)
			}
		} else {
			csvData = append([]byte{0xef, 0xbb, 0xbf}, csvData...)
		}
		archive := billZIP(t, csvData)
		requests := 0
		client := &http.Client{Transport: billRoundTripper(func(r *http.Request) (*http.Response, error) {
			requests++
			var body []byte
			if r.URL.Path == huifuTradeBillPath {
				var req struct {
					Data map[string]string `json:"data"`
					Sign string            `json:"sign"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Fatal(err)
				}
				content, _ := huifuJSONSignText(req.Data)
				if err := rsaSHA256Verify(&key.PublicKey, []byte(content), req.Sign); err != nil {
					t.Fatal(err)
				}
				if req.Data["file_date"] != "20261107" || req.Data["bill_type"] != "TRADE_BILL" || req.Data["req_seq_id"] == "" || req.Data["huifu_id"] != "merchant" {
					t.Fatalf("wrong request: %v", req.Data)
				}
				// Nested keys intentionally not sorted, matching official signing.
				raw := `{"resp_code":"00000000","req_date":"` + req.Data["req_date"] + `","req_seq_id":"` + req.Data["req_seq_id"] + `","file_details":[{"huifu_id":"merchant","download_url":"https://file.cloudpnr.com/trade.zip?Signature=secret","bill_type":"TRADE_BILL","file_date":"20261107"}]}`
				body = signedBillResponse(t, key, raw)
			} else {
				if r.Method != "GET" || r.URL.Hostname() != "file.cloudpnr.com" || r.Header.Get("Authorization") != "" {
					t.Fatalf("invalid download request")
				}
				body = archive
			}
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
		})}
		p := NewHuifuJspayProvider(client)
		p.now = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC) }
		rows, err := p.DownloadTradeBill(context.Background(), cfg, time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC))
		if err != nil || len(rows) != 1 || requests != 2 {
			t.Fatalf("rows=%+v err=%v requests=%d", rows, err, requests)
		}
		if rows[0].AmountFen != 49900 || rows[0].MerchantOrderNo != "order" || rows[0].ProviderTradeNo != "hf-trade" || rows[0].PaidAt.IsZero() {
			t.Fatalf("incorrect CSV mapping: %+v", rows)
		}
	}
}

func TestHuifuEmptyBillRequiresMatchingSuccessfulTask(t *testing.T) {
	for _, tc := range []struct{ state, merchant, dataDate, code, want string }{
		{"S", "merchant", "20261106", huifuSuccessCode, ""},
		{"S", "merchant", "", huifuSuccessCode, ""},
		{"", "merchant", "20261106", huifuSuccessCode, "huifu_bill_not_ready"},
		{"P", "merchant", "20261106", huifuSuccessCode, "huifu_bill_not_ready"},
		{"F", "merchant", "20261106", huifuSuccessCode, "huifu_bill_generation_failed"},
		{"UNKNOWN", "merchant", "20261106", huifuSuccessCode, "huifu_bill_task_invalid"},
		{"S", "other", "20261106", huifuSuccessCode, "huifu_bill_identity_mismatch"},
		{"S", "merchant", "20261105", huifuSuccessCode, "huifu_bill_identity_mismatch"},
		{"S", "merchant", "20261106", "22000000", "huifu_bill_query_22000000"},
	} {
		cfg, key := paymentFixture(t)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var req struct {
				Data map[string]string `json:"data"`
			}
			_ = json.NewDecoder(r.Body).Decode(&req)
			data := map[string]any{"resp_code": tc.code, "req_date": req.Data["req_date"], "req_seq_id": req.Data["req_seq_id"], "file_details": []any{}}
			if tc.state != "" {
				data["task_details"] = []any{map[string]string{"huifu_id": tc.merchant, "bill_type": "TRADE_BILL", "data_date": tc.dataDate, "task_stat": tc.state}}
			}
			raw, _ := huifuJSON(data)
			_, _ = w.Write(signedBillResponse(t, key, string(raw)))
		}))
		p := NewHuifuJspayProvider(server.Client())
		p.baseURL = server.URL
		p.now = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC) }
		rows, err := p.DownloadTradeBill(context.Background(), cfg, time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC))
		server.Close()
		if tc.want == "" {
			if err != nil || len(rows) != 0 {
				t.Fatalf("empty completed bill: %+v %v", rows, err)
			}
		} else {
			var providerErr *ProviderError
			if !errors.As(err, &providerErr) || providerErr.Code != tc.want || errors.Is(err, ErrTradeBillNotFound) {
				t.Fatalf("task=%+v err=%v", tc, err)
			}
		}
	}
}

func TestHuifuBillRejectsInvalidRowsAndExcludesRefunds(t *testing.T) {
	p := NewHuifuJspayProvider(nil)
	date := time.Date(2026, 11, 6, 0, 0, 0, 0, huifuLocation())
	for _, tc := range []struct {
		name    string
		change  func([]string, []string)
		wantErr bool
		count   int
	}{
		{"valid", nil, false, 1},
		{"refund", func(_, row []string) { row[4] = "交易退款" }, false, 0},
		{"failed", func(_, row []string) { row[7] = "失败" }, false, 0},
		{"wechat", func(_, row []string) { row[5] = "微信正扫" }, false, 0},
		{"wrong merchant", func(_, row []string) { row[0] = "other" }, true, 0},
		{"wrong day", func(_, row []string) { row[8] = "20261105" }, true, 0},
		{"missing order", func(_, row []string) { row[2] = "" }, true, 0},
		{"conflicting order", func(_, row []string) { row[3] = "other-order" }, true, 0},
		{"invalid amount", func(_, row []string) { row[6] = "1.234" }, true, 0},
		{"unknown status", func(_, row []string) { row[7] = "处理中" }, true, 0},
		{"invalid time", func(_, row []string) { row[9] = "" }, true, 0},
		{"missing header", func(header, _ []string) { header[1] = "other" }, true, 0},
		{"duplicate header", func(header, _ []string) { header[1] = "商户号" }, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rows, err := p.parseTradeCSV(context.Background(), officialTradeCSV(t, tc.change), "merchant", date)
			if (err != nil) != tc.wantErr || len(rows) != tc.count {
				t.Fatalf("rows=%+v err=%v", rows, err)
			}
		})
	}
	remaining := int64(10)
	if _, err := p.parseBillArchive(context.Background(), billZIP(t, officialTradeCSV(t, nil)), "merchant", date, &remaining); err == nil {
		t.Fatal("oversized expanded archive accepted")
	}
	remaining = huifuBillExpandedLimit
	if _, err := p.parseBillArchive(context.Background(), []byte("not zip"), "merchant", date, &remaining); err == nil {
		t.Fatal("invalid ZIP accepted")
	}
}

func TestHuifuBillDownloadsRestrictHostAndRedactSignedURL(t *testing.T) {
	for _, raw := range []string{"http://file.cloudpnr.com/a", "https://127.0.0.1/a", "https://file.cloudpnr.com.evil.test/a", "https://user:secret@file.cloudpnr.com/a", "https://file.cloudpnr.com:444/a"} {
		if validateHuifuBillURL(raw) == nil {
			t.Fatalf("unsafe URL accepted: %s", raw)
		}
	}
	p := NewHuifuJspayProvider(&http.Client{Transport: billRoundTripper(func(*http.Request) (*http.Response, error) { return nil, errors.New("transport failed") })})
	_, err := p.downloadBillArchive(context.Background(), Config{}, "https://file.cloudpnr.com/a?Signature=secret")
	if err == nil || strings.Contains(err.Error(), "Signature") || strings.Contains(err.Error(), "secret") {
		t.Fatalf("leaked URL: %v", err)
	}
	calls := 0
	p.client.Transport = billRoundTripper(func(*http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://evil.test/private"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	if _, err := p.downloadBillArchive(context.Background(), Config{}, "https://file.cloudpnr.com/a"); err == nil || calls != 1 {
		t.Fatal("download followed redirect")
	}
}

func TestHuifuBillRejectsUntrustedOrMisboundFilesBeforeDownload(t *testing.T) {
	for _, kind := range []string{"signature", "request", "merchant", "date", "type", "url", "duplicate"} {
		t.Run(kind, func(t *testing.T) {
			cfg, key := paymentFixture(t)
			downloads := 0
			p := NewHuifuJspayProvider(&http.Client{Transport: billRoundTripper(func(r *http.Request) (*http.Response, error) {
				var body []byte
				if r.Method == http.MethodGet {
					downloads++
					body = billZIP(t, officialTradeCSV(t, nil), officialTradeCSV(t, nil))
				} else {
					var req struct {
						Data map[string]string `json:"data"`
					}
					_ = json.NewDecoder(r.Body).Decode(&req)
					file := map[string]string{"huifu_id": "merchant", "file_date": "20261107", "bill_type": "TRADE_BILL", "download_url": "https://file.cloudpnr.com/trade.zip"}
					data := map[string]any{"resp_code": huifuSuccessCode, "req_date": req.Data["req_date"], "req_seq_id": req.Data["req_seq_id"], "file_details": []any{file}}
					switch kind {
					case "request":
						data["req_seq_id"] = "wrong"
					case "merchant":
						file["huifu_id"] = "wrong"
					case "date":
						file["file_date"] = "20261106"
					case "type":
						file["bill_type"] = "SETTLE_BILL"
					case "url":
						file["download_url"] = "https://evil.test/a?Signature=secret"
					}
					raw, _ := huifuJSON(data)
					body = signedBillResponse(t, key, string(raw))
					if kind == "signature" {
						body = bytes.Replace(body, []byte("merchant"), []byte("tampered"), 1)
					}
				}
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(bytes.NewReader(body))}, nil
			})})
			p.now = func() time.Time { return time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC) }
			rows, err := p.DownloadTradeBill(context.Background(), cfg, time.Date(2026, 11, 6, 0, 0, 0, 0, time.UTC))
			if err == nil || len(rows) != 0 || strings.Contains(err.Error(), "secret") {
				t.Fatalf("unsafe result: %+v %v", rows, err)
			}
			if kind != "duplicate" && downloads != 0 {
				t.Fatal("untrusted file downloaded")
			}
		})
	}
}
