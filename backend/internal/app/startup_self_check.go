package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/pluginhost"
)

func (s *Service) newCoreModuleHost() *kernel.ModuleHost {
	host := kernel.NewModuleHost()
	_ = host.Register(
		kernel.FuncSelfCheckModule{
			ModuleName: "encrypted-secrets",
			Check:      s.selfCheckEncryptedSecrets,
		},
		pluginhost.SelfCheckModule(s.pluginRuntimeErr, func() []pluginhost.View {
			if s.pluginRuntime == nil {
				return nil
			}
			return s.pluginRuntime.list()
		}),
	)
	return host
}

// RunStartupSelfChecks 通过统一模块内核执行启动期体检（密文验签、插件完整性等），
// 输出脱敏结构化日志并缓存最近一次体检报告供健康诊断接口查询。
func (s *Service) RunStartupSelfChecks(ctx context.Context) []kernel.SelfCheckReport {
	if s.moduleHost == nil {
		s.moduleHost = s.newCoreModuleHost()
	}
	reports := s.moduleHost.SelfCheckAll(ctx)
	s.selfCheckMu.Lock()
	s.selfCheckReports = cloneSelfCheckReports(reports)
	s.selfCheckMu.Unlock()

	for _, report := range reports {
		if report.OK {
			slog.Info("startup self-check passed", "module", report.Module, "checked", report.Checked, "duration_ms", report.DurationMs)
			continue
		}
		slog.Error("startup self-check found issues", "module", report.Module, "checked", report.Checked, "issue_count", len(report.Issues), "duration_ms", report.DurationMs)
		for _, issue := range report.Issues {
			slog.Error("startup self-check issue", "module", issue.Module, "code", issue.Code, "severity", issue.Severity, "target", issue.Target, "summary", issue.Summary)
		}
	}
	return reports
}

// StartupSelfCheckReports 返回最近一次启动自检结果快照（只读副本）。
func (s *Service) StartupSelfCheckReports() []kernel.SelfCheckReport {
	s.selfCheckMu.RLock()
	defer s.selfCheckMu.RUnlock()
	return cloneSelfCheckReports(s.selfCheckReports)
}

func cloneSelfCheckReports(reports []kernel.SelfCheckReport) []kernel.SelfCheckReport {
	if len(reports) == 0 {
		return nil
	}
	out := make([]kernel.SelfCheckReport, len(reports))
	for i, r := range reports {
		out[i] = r
		if len(r.Issues) > 0 {
			out[i].Issues = append([]kernel.SelfCheckIssue(nil), r.Issues...)
		}
	}
	return out
}

func (s *Service) selfCheckEncryptedSecrets(ctx context.Context) kernel.SelfCheckReport {
	report := kernel.SelfCheckReport{Module: "encrypted-secrets", OK: true}
	if s.repo == nil {
		return report
	}
	records, err := s.repo.ListEncryptedSecretRecords(ctx)
	if err != nil {
		report.OK = false
		report.Issues = append(report.Issues, kernel.SelfCheckIssue{
			Module:   "encrypted-secrets",
			Code:     "secret_scan_query_failed",
			Severity: kernel.SelfCheckSeverityError,
			Summary:  "启动自检扫描加密配置表失败",
		})
		return report
	}
	for _, rec := range records {
		if !rec.IsJSON {
			report.Checked++
			if _, decryptErr := s.decryptSettingSecret(strings.TrimSpace(rec.Value)); decryptErr != nil {
				report.OK = false
				report.Issues = append(report.Issues, kernel.SelfCheckIssue{
					Module:   "encrypted-secrets",
					Code:     "secret_decrypt_mismatch",
					Severity: kernel.SelfCheckSeverityError,
					Target:   fmt.Sprintf("%s:%s.%s", rec.Table, rec.RecordID, rec.Field),
					Summary:  "加密字段无法用当前 .settings-key 解密，访问该配置将触发 500 报错",
				})
			}
			continue
		}
		tokens := extractEncryptedTokensFromJSON(rec.Value)
		for _, tok := range tokens {
			report.Checked++
			if _, decryptErr := s.decryptSettingSecret(tok.value); decryptErr != nil {
				report.OK = false
				target := fmt.Sprintf("%s:%s.%s", rec.Table, rec.RecordID, rec.Field)
				if tok.path != "" {
					target += "#" + tok.path
				}
				report.Issues = append(report.Issues, kernel.SelfCheckIssue{
					Module:   "encrypted-secrets",
					Code:     "secret_decrypt_mismatch",
					Severity: kernel.SelfCheckSeverityError,
					Target:   target,
					Summary:  "JSON 内嵌加密字段无法用当前 .settings-key 解密",
				})
			}
		}
	}
	return report
}

type jsonEncryptedToken struct {
	path  string
	value string
}

func extractEncryptedTokensFromJSON(raw string) []jsonEncryptedToken {
	var parsed any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil
	}
	var out []jsonEncryptedToken
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch typed := v.(type) {
		case string:
			trimmed := strings.TrimSpace(typed)
			if strings.HasPrefix(trimmed, encryptedSettingPrefix) {
				out = append(out, jsonEncryptedToken{path: prefix, value: trimmed})
			}
		case map[string]any:
			for k, child := range typed {
				next := k
				if prefix != "" {
					next = prefix + "." + k
				}
				walk(next, child)
			}
		case []any:
			for idx, child := range typed {
				walk(fmt.Sprintf("%s[%d]", prefix, idx), child)
			}
		}
	}
	walk("", parsed)
	return out
}
