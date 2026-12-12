package app

import (
	"encoding/json"
	"fmt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"huabutv/backend/internal/assets"
	"huabutv/backend/internal/mediaextension"
	"huabutv/backend/internal/model"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMediaR2ProfilesPreserveAliyunAndHideSecrets(t *testing.T) {
	s := newResourceTestService(t)
	admin := &model.User{ID: "admin", Role: model.UserRoleAdmin}
	user := &model.User{ID: "user", Role: model.UserRoleUser}
	ali := OSSSettingRequest{Enabled: true, Provider: "aliyun", Bucket: "original-bucket", Endpoint: "https://oss-cn-qingdao.aliyuncs.com", AccessKeyID: "test-ali-id", AccessKeySecret: "test-ali-secret", PublicBaseURL: "https://www.huabutv.com", CDNBaseURL: "https://cdn.huabutv.com"}
	if _, err := s.UpdateOSSSetting(admin, ali); err != nil {
		t.Fatal(err)
	}
	req := OSSSettingRequest{Bucket: "huabutv", Endpoint: "https://example.r2.cloudflarestorage.com", AccessKeyID: "test-r2-id", AccessKeySecret: "test-r2-secret", CDNBaseURL: "https://huabutv.gway.dev", PublicBaseURL: "https://www.huabutv.com", Region: "auto", CDNAuthMode: "public"}
	if _, err := s.SaveR2Setting(user, req); err == nil {
		t.Fatal("non-admin saved R2")
	}
	if _, err := s.SavedR2Setting(user); err == nil {
		t.Fatal("non-admin read R2")
	}
	if _, err := s.SaveR2Setting(admin, req); err != nil {
		t.Fatal(err)
	}
	_, current, err := s.readOSSSetting()
	if err != nil || current.Provider != "aliyun" || current.AccessKeySecret != ali.AccessKeySecret {
		t.Fatal("R2 save changed Aliyun")
	}
	req.AccessKeySecret = ""
	v, err := s.SaveR2Setting(admin, req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(v)
	if strings.Contains(string(raw), "test-r2-secret") || !v.HasAccessKeySecret {
		t.Fatal("secret exposed or lost")
	}
	saved, err := s.readR2Profile()
	if err != nil || saved.AccessKeySecret != "test-r2-secret" {
		t.Fatal("blank secret did not preserve saved key")
	}
	row, err := s.repo.SystemSetting(r2ProfileKey)
	if err != nil || strings.Contains(row.ValueJSON, "test-r2-secret") {
		t.Fatal("unencrypted profile")
	}
	if _, err = s.RestoreAliyunSetting(admin); err != nil {
		t.Fatal(err)
	}
	_, current, err = s.readOSSSetting()
	if err != nil || current.Bucket != ali.Bucket || current.AccessKeySecret != ali.AccessKeySecret {
		t.Fatal("Aliyun restore lost configuration")
	}
}

func TestMediaRelayStreamsAndFallsBackToAuthorizedR2(t *testing.T) {
	s := newResourceTestService(t)
	failure := true
	cache := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer internal-secret" {
			t.Error("missing internal auth")
		}
		var f mediaextension.Fetch
		if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		if f.ResourceID != "media-r1" || f.Range != "bytes=0-2" {
			t.Error("wrong cache metadata")
		}
		if failure {
			w.WriteHeader(502)
			return
		}
		w.Header().Set("Content-Length", "3")
		w.Header().Set("Content-Range", "bytes 0-2/5")
		w.WriteHeader(206)
		w.Write([]byte("med"))
	}))
	defer cache.Close()
	t.Setenv("MEDIA_CACHE_URL", cache.URL)
	t.Setenv("MEDIA_CACHE_TOKEN", "internal-secret")
	t.Setenv("MEDIA_ORIGIN_HOSTS", "example.com")
	value := ossSettingValue{Provider: "s3", S3Preset: "r2", Enabled: true, Endpoint: "https://example.com", Bucket: "test-media", Region: "auto", AccessKeyID: "test-id", AccessKeySecret: "test-secret", CDNBaseURL: "https://example.com", MediaDelivery: mediaextension.Normalize(mediaextension.Policy{Enabled: true})}
	value.Delivery.CDNAuthMode = "public"
	value.Delivery.RequireCDN = true
	if err := s.saveStorageProfile(ossSettingKey, "admin", value); err != nil {
		t.Fatal(err)
	}
	resource := &model.Resource{ID: "media-r1", UserID: "owner", Provider: "s3", Endpoint: value.Endpoint, Bucket: value.Bucket, ObjectKey: "media.png", MimeType: "image/png", Size: 5, Status: model.ResourceStatusReady}
	if err := s.repo.CreateResource(resource); err != nil {
		t.Fatal(err)
	}
	expires := fmt.Sprint(time.Now().Add(time.Hour).Unix())
	signature, err := s.signPublicResource(resource.ID+"\noriginal\nrelay", expires)
	if err != nil {
		t.Fatal(err)
	}
	options := ResourceAccessOptions{Purpose: assets.PurposeDisplay, Variant: assets.VariantOriginal}
	d, err := s.PrepareMediaRelay(t.Context(), resource.ID, expires, signature, options, "bytes=0-2", false)
	if err != nil || d.Stream != nil || d.Access.Delivery != assets.DeliveryCDN {
		t.Fatal("fallback failed", err)
	}
	failure = false
	d, err = s.PrepareMediaRelay(t.Context(), resource.ID, expires, signature, options, "bytes=0-2", false)
	if err != nil {
		t.Fatal(err)
	}
	if d.Stream == nil || d.Stream.StatusCode != 206 || d.Stream.ContentRange != "bytes 0-2/5" {
		t.Fatal("range stream missing")
	}
	b, _ := io.ReadAll(d.Stream.Body)
	d.Stream.Body.Close()
	if string(b) != "med" {
		t.Fatal("wrong relay data")
	}
	if _, err = s.PrepareMediaRelay(t.Context(), "other-id", expires, signature, options, "", false); err == nil {
		t.Fatal("signature reused for another resource")
	}
}

func TestMediaPolicyAndRelayAuthorization(t *testing.T) {
	s := newResourceTestService(t)
	t.Setenv("MEDIA_CACHE_URL", "")
	p, err := s.MediaDeliveryPolicy()
	if err != nil || p.Enabled {
		t.Fatal("policy enabled without cache service")
	}
	expires := time.Now().Add(time.Hour)
	r := &model.Resource{ID: "resource-a"}
	signed, err := s.mediaRelayURL(r, assets.VariantOriginal, expires)
	if err != nil || signed == "" {
		t.Fatal(err)
	}
	if _, err = s.PrepareMediaRelay(t.Context(), r.ID, "1", "invalid", ResourceAccessOptions{Variant: assets.VariantOriginal}, "", false); err == nil {
		t.Fatal("invalid signature accepted")
	}
	invalid := mediaextension.Normalize(mediaextension.Policy{})
	invalid.LatencyThresholdMs = -1
	if _, err = s.UpdateOSSSetting(&model.User{ID: "admin", Role: model.UserRoleAdmin}, OSSSettingRequest{PublicBaseURL: "https://www.huabutv.com", MediaDelivery: &invalid}); err == nil {
		t.Fatal("invalid policy accepted")
	}
}

func TestMediaMigrationReferenceRewriteIsScopedAndIdempotent(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("CREATE TABLE assets (id TEXT PRIMARY KEY, payload_json TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("CREATE TABLE system_settings (key TEXT PRIMARY KEY, value_json TEXT)").Error; err != nil {
		t.Fatal(err)
	}
	old := "https://old.example/a.png"
	next := "https://huabutv.gway.dev/migrated/a.png"
	if err = db.Exec("INSERT INTO assets VALUES (?,?)", "a", `{"url":"`+old+`","prompt":"`+old+`"}`).Error; err != nil {
		t.Fatal(err)
	}
	if err = db.Exec("INSERT INTO system_settings VALUES (?,?)", "payment", `{"url":"`+old+`"}`).Error; err != nil {
		t.Fatal(err)
	}
	log := filepath.Join(t.TempDir(), "refs.jsonl")
	n, err := rewriteMigrationReferences(db, map[string]string{old: next}, log)
	if err != nil || n != 1 {
		t.Fatal(n, err)
	}
	var row struct{ PayloadJSON string }
	db.Table("assets").First(&row)
	if !strings.Contains(row.PayloadJSON, `"url":"`+next+`"`) || !strings.Contains(row.PayloadJSON, `"prompt":"`+old+`"`) {
		t.Fatal("rewrote unrelated text")
	}
	n, err = rewriteMigrationReferences(db, map[string]string{old: next}, log)
	if err != nil || n != 0 {
		t.Fatal("not idempotent", n, err)
	}
	var settings struct{ ValueJSON string }
	db.Table("system_settings").First(&settings)
	if !strings.Contains(settings.ValueJSON, old) {
		t.Fatal("payment setting altered")
	}
	if err = db.AutoMigrate(&model.Resource{}); err != nil {
		t.Fatal(err)
	}
	if !db.Migrator().HasColumn(&model.Resource{}, "e_tag") {
		t.Fatal("migration ETag column mismatch")
	}
}
