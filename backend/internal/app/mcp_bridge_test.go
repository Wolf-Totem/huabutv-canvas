package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	_ "modernc.org/sqlite"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/repository"
)

func newPureGoMCPBridgeTestService(t *testing.T) (*Service, *gorm.DB) {
	t.Helper()
	db, err := gorm.Open(sqlite.Dialector{DriverName: "sqlite", DSN: filepath.Join(t.TempDir(), "mcp_bridge.db")}, &gorm.Config{})
	if err != nil {
		t.Fatalf("open pure-go sqlite: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	if err := db.AutoMigrate(&model.User{}, &model.CreditAccount{}, &model.CreditLedgerEntry{}, &model.SystemSetting{}); err != nil {
		t.Fatalf("migrate test tables: %v", err)
	}
	return &Service{repo: repository.New(db), dataDir: t.TempDir()}, db
}

func TestMCPBridgeSignTicketAndFormatCredits(t *testing.T) {
	secret := "0123456789abcdef0123456789abcdef"
	user := &model.User{ID: "u-1", Username: "laoxiong", DisplayName: "老兄"}
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)

	ticket, err := MCPBridgeSignTicket(user, secret, now)
	if err != nil {
		t.Fatalf("sign ticket: %v", err)
	}
	parts := strings.Split(ticket, ".")
	if len(parts) != 2 {
		t.Fatalf("unexpected ticket parts: %q", ticket)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(mcpTicketSignatureDomain))
	mac.Write([]byte(parts[0]))
	wantSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if parts[1] != wantSig {
		t.Fatalf("signature mismatch: got %q want %q", parts[1], wantSig)
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode payload: %v", err)
	}
	var payload mcpBridgeTicketPayload
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("unmarshal payload: %v", err)
	}
	if payload.UserID != "u-1" || payload.DisplayName != "老兄" || payload.ExpiresAt != now.Add(60*time.Second).Unix() || len(payload.Nonce) != 32 {
		t.Fatalf("unexpected payload: %+v", payload)
	}

	if _, err := MCPBridgeSignTicket(user, "short", now); err == nil {
		t.Fatal("expected short secret to fail")
	}
	if got := formatMCPCredits(12_500_000); got != "12.5" {
		t.Fatalf("formatMCPCredits(12.5) = %q", got)
	}
	if got := formatMCPCredits(3_000_000); got != "3" {
		t.Fatalf("formatMCPCredits(3) = %q", got)
	}
	if got := formatMCPCredits(0); got != "0" {
		t.Fatalf("formatMCPCredits(0) = %q", got)
	}
}

func TestMCPBridgeAccountTaskAndOutputs(t *testing.T) {
	s, db := newPureGoMCPBridgeTestService(t)
	user := &model.User{
		ID:          "usr-mcp-1",
		Username:    "mcpuser",
		DisplayName: "MCP测试号",
		Email:       "mcp@example.com",
		Role:        model.UserRoleUser,
		Status:      model.UserStatusActive,
		UserGroup:   "vip",
	}
	if err := db.Create(user).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := db.Create(&model.CreditAccount{
		ID:                    "personal:usr-mcp-1",
		Kind:                  "personal",
		UserID:                user.ID,
		AvailableMicrocredits: 25_500_000,
		ReservedMicrocredits:  1_000_000,
	}).Error; err != nil {
		t.Fatalf("create wallet: %v", err)
	}

	account, err := s.MCPBridgeAccount(user.ID)
	if err != nil {
		t.Fatalf("MCPBridgeAccount: %v", err)
	}
	if account.UserID != user.ID || account.AvailableCredits != "25.5" || account.ReservedCredits != "1" || account.UserGroup != "vip" {
		t.Fatalf("unexpected account: %+v", account)
	}

	// Disabled user must be blocked.
	if err := db.Model(user).Update("status", model.UserStatusDisabled).Error; err != nil {
		t.Fatalf("disable user: %v", err)
	}
	if _, err := s.MCPBridgeAccount(user.ID); err == nil {
		t.Fatal("expected disabled user to be rejected")
	}

	ids := extractAllTaskOutputResources(`{"images":[{"storageKey":"resource:img-1"},{"resourceId":"img-2","url":"/api/resources/img-1/file"}]}`)
	if len(ids) != 2 || ids[0] != "img-1" || ids[1] != "img-2" {
		t.Fatalf("unexpected extracted ids: %+v", ids)
	}
}
