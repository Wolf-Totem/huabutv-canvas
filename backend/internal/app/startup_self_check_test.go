package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"huabutv/backend/internal/database"
	"huabutv/backend/internal/kernel"
	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"
)

func TestStartupSelfCheckDetectsMismatchedSettingsKey(t *testing.T) {
	db, err := database.Open(database.Config{Driver: "sqlite", DSN: "file:startup-self-check?mode=memory&cache=shared"})
	if err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateSchema(db); err != nil {
		t.Fatal(err)
	}
	repo := repository.New(db)

	// 先用目录 A 的 .settings-key 加密一条渠道密钥与一条内嵌系统配置密文
	dirA := t.TempDir()
	svcA := New(repo, dirA)
	cipherChannel, err := svcA.encryptSettingSecret("sk-channel-demo-secret-123456")
	if err != nil {
		t.Fatal(err)
	}
	cipherEmbedded, err := svcA.encryptSettingSecret("sk-embedded-demo-secret-789012")
	if err != nil {
		t.Fatal(err)
	}

	if err := db.Create(&model.ModelChannel{
		ID:        "CHANNEL_TEST_01",
		Scope:     model.ChannelScopeSystem,
		Enabled:   true,
		Name:      "test-channel",
		APIFormat: "openai",
		BaseURL:   "https://example.com/v1",
		APIKey:    cipherChannel,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.SystemSetting{
		Key:       "blockout_video_skill_config",
		ValueJSON: `{"nested":{"apiKey":"` + cipherEmbedded + `"}}`,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// 同密钥目录 A 下：自检必须全部通过
	reportsOK := svcA.RunStartupSelfChecks(context.Background())
	if len(reportsOK) < 2 {
		t.Fatalf("expected >= 2 self-check reports, got %d", len(reportsOK))
	}
	var secretReportOK kernel.SelfCheckReport
	for _, r := range reportsOK {
		if r.Module == "encrypted-secrets" {
			secretReportOK = r
		}
	}
	if !secretReportOK.OK || secretReportOK.Checked != 2 || len(secretReportOK.Issues) != 0 {
		t.Fatalf("expected encrypted-secrets self-check OK with 2 checked, got %+v", secretReportOK)
	}

	// 换一个不同 .settings-key 的目录 B：自检必须立即抓出两条不匹配的密文，且不能泄漏明文
	dirB := t.TempDir()
	if err := os.WriteFile(filepath.Join(dirB, ".settings-key"), []byte("0123456789abcdef0123456789abcdef"), 0o600); err != nil {
		t.Fatal(err)
	}
	svcB := New(repo, dirB)
	reportsFail := svcB.RunStartupSelfChecks(context.Background())
	var secretReportFail kernel.SelfCheckReport
	for _, r := range reportsFail {
		if r.Module == "encrypted-secrets" {
			secretReportFail = r
		}
	}
	if secretReportFail.OK {
		t.Fatalf("expected encrypted-secrets self-check to fail with wrong key, got %+v", secretReportFail)
	}
	if len(secretReportFail.Issues) != 2 {
		t.Fatalf("expected 2 issues (channel + system_settings), got %+v", secretReportFail.Issues)
	}
	for _, issue := range secretReportFail.Issues {
		if strings.Contains(issue.Summary, "sk-") || strings.Contains(issue.Target, "sk-") {
			t.Fatalf("self-check issue leaked secret plaintext: %+v", issue)
		}
	}

	// 确认 decryptSettingSecret 返回实现 kernel.DiagnosticError 的结构化诊断错误
	_, decryptErr := svcB.decryptSettingSecret(cipherChannel)
	var diag kernel.DiagnosticError
	if !errors.As(decryptErr, &diag) || diag.DiagnosticCode() != "secret_decrypt_failed" {
		t.Fatalf("expected kernel.DiagnosticError(secret_decrypt_failed), got %T %v", decryptErr, decryptErr)
	}
}
