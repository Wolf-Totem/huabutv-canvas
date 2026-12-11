package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"time"
)

// PaymentRPCRequest matches the stateless stdin/stdout payment-rpc/v1 plugin ABI
// so external payment binaries (e.g., Huifu/Alipay/Stripe) plug in without modifying the kernel.
type PaymentRPCRequest struct {
	ABI    string         `json:"abi"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

type PaymentRPCResponse struct {
	OK     bool           `json:"ok"`
	Result map[string]any `json:"result,omitempty"`
	Error  string         `json:"error,omitempty"`
}

func InvokePaymentPluginRPC(ctx context.Context, binaryPath, method string, params map[string]any) (*PaymentRPCResponse, error) {
	reqCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	rawReq, err := json.Marshal(PaymentRPCRequest{ABI: "payment-rpc/v1", Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(reqCtx, binaryPath)
	cmd.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin"}
	cmd.Stdin = bytes.NewReader(rawReq)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("支付插件执行失败: %w", err)
	}
	if stdout.Len() > 2<<20 {
		return nil, fmt.Errorf("支付插件输出超过 2MiB 限制")
	}
	var resp PaymentRPCResponse
	if err := json.Unmarshal(stdout.Bytes(), &resp); err != nil {
		return nil, fmt.Errorf("支付插件返回非合法 JSON: %w", err)
	}
	if !resp.OK {
		return &resp, fmt.Errorf("支付插件返回错误: %s", resp.Error)
	}
	return &resp, nil
}
