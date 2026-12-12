package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	huifu "huabutv/backend/extensions/payment-huifu"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/payment"
)

// ReconcileLegacyHuifuOrder is only called by the offline, explicit-allowlist
// maintenance command. It does not install a plugin or change its lifecycle.
func (s *Service) ReconcileLegacyHuifuOrder(ctx context.Context, id string, closeOrder bool) (payment.Result, error) {
	if os.Getenv("CANVAS_HUIFU_MAINTENANCE_CONFIRM") != "verified-backup-no-workers" {
		return payment.Result{}, errors.New("offline Huifu maintenance confirmation required")
	}
	key, err := os.ReadFile(filepath.Join(s.dataDir, ".settings-key"))
	if err != nil || len(key) != 32 {
		return payment.Result{}, errors.New("existing settings key required")
	}
	order, err := s.repo.PaymentOrder(id)
	if err != nil {
		return payment.Result{}, err
	}
	if order.ProviderID != huifu.ProviderHuifuJspay || order.PluginID != huifu.PluginHuifuJspay || order.PluginVersion != "1.0.0" || order.Status != model.PaymentOrderClosing {
		return payment.Result{}, errors.New("only allowlisted closing domestic Huifu 1.0.0 orders may be reconciled")
	}
	// Restrict the replacement adapter to this stack frame. The running host's
	// registry and all other providers remain untouched.
	registry, err := payment.NewRegistry(huifu.NewHuifuJspayProvider(&http.Client{Transport: legacyHuifuAuditTransport{}, Timeout: 15 * time.Second}))
	if err != nil {
		return payment.Result{}, err
	}
	maintenance := &Service{repo: s.repo, dataDir: s.dataDir, paymentRegistry: registry}
	provider, _, config, err := maintenance.paymentRuntimeForOrder(order)
	if err != nil {
		return payment.Result{}, err
	}
	if !closeOrder {
		return provider.QueryOrder(ctx, config, paymentOrderQuery(order))
	}
	if err := maintenance.closePaymentOrder(ctx, order); err != nil {
		return payment.Result{}, err
	}
	updated, err := s.repo.PaymentOrder(id)
	if err != nil {
		return payment.Result{}, err
	}
	return payment.Result{MerchantOrderNo: updated.MerchantOrderNo, ProviderStatus: updated.ProviderStatus, Paid: updated.Status == model.PaymentOrderCredited, Closed: updated.Status == model.PaymentOrderClosed}, nil
}

// Emit only business status fields. Neither request credentials nor payer
// account details are recorded; the adapter still verifies the original body.
type legacyHuifuAuditTransport struct{}

func (legacyHuifuAuditTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err != nil {
		return response, err
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	response.Body.Close()
	if err != nil {
		return nil, err
	}
	response.Body = io.NopCloser(bytes.NewReader(body))
	var envelope map[string]json.RawMessage
	var data map[string]any
	if json.Unmarshal(body, &envelope) == nil {
		raw := envelope["data"]
		var text string
		if json.Unmarshal(raw, &text) == nil {
			raw = json.RawMessage(text)
		}
		if json.Unmarshal(raw, &data) == nil {
			safe := map[string]any{"path": request.URL.Path, "httpStatus": response.StatusCode}
			for _, key := range []string{"resp_code", "resp_desc", "trans_stat", "org_trans_stat", "close_stat", "req_date", "org_req_date", "end_time", "bank_message", "trans_amt"} {
				if value, ok := data[key]; ok {
					safe[key] = value
				}
			}
			json.NewEncoder(os.Stdout).Encode(map[string]any{"channelEvidence": safe})
		}
	}
	return response, nil
}
