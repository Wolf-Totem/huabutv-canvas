package mediaextension

import "fmt"

type Policy struct {
	Enabled                 bool   `json:"enabled"`
	NetworkProbeEnabled     bool   `json:"networkProbeEnabled"`
	ManualRoute             string `json:"manualRoute"`
	LatencyThresholdMs      int    `json:"latencyThresholdMs"`
	ProbeTimeoutMs          int    `json:"probeTimeoutMs"`
	RouteDecisionTTLSeconds int    `json:"routeDecisionTtlSeconds"`
}

func Normalize(p Policy) Policy {
	if p == (Policy{}) {
		p.NetworkProbeEnabled = true
	}
	if p.ManualRoute == "" {
		p.ManualRoute = "r2"
	}
	if p.LatencyThresholdMs == 0 {
		p.LatencyThresholdMs = 800
	}
	if p.ProbeTimeoutMs == 0 {
		p.ProbeTimeoutMs = 2500
	}
	if p.RouteDecisionTTLSeconds == 0 {
		p.RouteDecisionTTLSeconds = 14400
	}
	return p
}
func Validate(p Policy) error {
	if p.ManualRoute != "r2" && p.ManualRoute != "server" {
		return fmt.Errorf("访问线路只能选择 R2 或服务器")
	}
	if p.LatencyThresholdMs < 100 || p.LatencyThresholdMs > 10000 {
		return fmt.Errorf("探测延迟阈值须为 100～10000 ms")
	}
	if p.ProbeTimeoutMs <= p.LatencyThresholdMs || p.ProbeTimeoutMs > 30000 {
		return fmt.Errorf("探测超时须大于延迟阈值且不超过 30000 ms")
	}
	if p.RouteDecisionTTLSeconds < 60 || p.RouteDecisionTTLSeconds > 86400 {
		return fmt.Errorf("线路记忆时间须为 60～86400 秒")
	}
	return nil
}
