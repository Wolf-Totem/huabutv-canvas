package app

import (
	"strings"
	"testing"

	"huabutv/backend/internal/model"
)

func TestProxyBillingCannotClaimAgentCapabilityPools(t *testing.T) {
	s, db := imageBillingService(t)
	features := defaultFeatureAvailability()
	features.CreditsEnabled = true
	saveAdmissionFeatures(t, s, features)
	if err := db.Create(&model.CreditAccount{UserID: "image-user", ImageAvailableMicrocredits: 1_000_000}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.ChannelModel{}).Where("id = ?", "image-model").Updates(map[string]any{"capability": "video"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&model.ChannelModelPriceTier{}).Where("id = ?", "image-tier").Updates(map[string]any{"billing_mode": "fixed_request", "unit_price_microcredits": 100}).Error; err != nil {
		t.Fatal(err)
	}
	for _, scene := range []string{"system_proxy", "cloud_agent", " cloud_agent_step ", "cloud_agent_context_compaction"} {
		order, err := s.ReserveProxyBillingWithBody("image-user", "image-channel", seedream55Model, "video", scene, "spoof-"+scene, 1, nil)
		if err == nil || order != nil {
			t.Fatalf("scene %q admitted image credits for video: %+v %v", scene, order, err)
		}
		if scene != "system_proxy" && !strings.Contains(err.Error(), "内部 Agent") {
			t.Fatalf("scene %q was not rejected at the public boundary: %v", scene, err)
		}
	}
	account, err := s.repo.CreditAccount("image-user")
	if err != nil || account.ImageAvailableMicrocredits != 1_000_000 || account.ImageReservedMicrocredits != 0 {
		t.Fatalf("denied proxy changed pool: %+v %v", account, err)
	}
	var count int64
	if err := db.Model(&model.BillingOrder{}).Count(&count).Error; err != nil || count != 0 {
		t.Fatalf("denied proxy persisted orders: %d %v", count, err)
	}
	// Real Agent orders are constructed internally and retain the official pool policy.
	order := &model.BillingOrder{ID: "real-agent", UserID: "image-user", IdempotencyKey: "real-agent", Capability: "text", Scene: "cloud_agent_step", BillingMode: "token", AmountMicrocredits: 100, ReservedAmountMicrocredits: 100, Status: model.BillingStatusReserved}
	if err := s.repo.ReserveBillingOrder(order); err != nil {
		t.Fatal(err)
	}
	if order.ImageReservedMicrocredits != 100 {
		t.Fatalf("real Agent no longer uses image pool: %+v", order)
	}
}

func TestPublicTaskCannotPadInternalAgentOperation(t *testing.T) {
	s := &Service{}
	for _, operation := range []string{"cloud_agent", " cloud_agent_step ", "\tcloud_agent_context_compaction\n"} {
		if _, err := s.CreateTask("user", CreateTaskRequest{Type: "canvas_video", Operation: operation}); err == nil || !strings.Contains(err.Error(), "Agent 接口") {
			t.Fatalf("public operation %q bypassed internal admission: %v", operation, err)
		}
	}
}
