package ecommerce

import (
	"strings"
	"testing"

	"huabutv/backend/internal/model"
)

func TestParseJSONAndRepairResilience(t *testing.T) {
	type item struct {
		Title   string   `json:"title"`
		Count   int      `json:"count"`
		Enabled bool     `json:"enabled"`
		Tags    []string `json:"tags"`
	}
	raw := "```json\n{\"title\": \"主图首屏\", \"count\": \"3\", \"enabled\": \"是\", \"tags\": \"极简、留白、质感\",}\n```"
	var got item
	if err := ParseJSON(raw, &got); err != nil {
		t.Fatalf("ParseJSON() error = %v", err)
	}
	if got.Title != "主图首屏" || got.Count != 3 || !got.Enabled || len(got.Tags) != 3 {
		t.Fatalf("unexpected coerced struct: %+v", got)
	}

	repaired, ok := RepairDirectionsTerminalObject(`{"recommendations":[{"title":"A"}]}`)
	if ok || repaired != "" {
		t.Fatalf("valid json should not trigger terminal repair")
	}
	repaired, ok = RepairDirectionsTerminalObject(`{"recommendations":[{"title":"A"]}`)
	if !ok || repaired != `{"recommendations":[{"title":"A"}]}` {
		t.Fatalf("RepairDirectionsTerminalObject = (%q, %v)", repaired, ok)
	}
	if LogExcerpt("你好世界123", 4) != "你好世界" {
		t.Fatalf("LogExcerpt rune truncation failed")
	}
}

func TestClaimGuardGroundsHardClaimsAndListsSoftInferredClaims(t *testing.T) {
	ev := ClaimEvidence{ProductName: "保温杯", Description: "日常便携水杯"}
	page := model.EcommercePlanTask{
		Prompt: "高品质不锈钢保温杯，获得 FDA 认证，500ml 大容量",
		Copy:   "便携随行\n通过国家认证，抗菌安心\n500ml 轻巧随身",
	}
	removed := GroundPageClaims(ev, model.EcommercePlan{}, &page, 0)
	if len(removed) == 0 {
		t.Fatalf("expected hard claims (FDA/国家认证/抗菌) to be grounded")
	}
	if !strings.Contains(page.Prompt, UnverifiedClaimMarker) {
		t.Fatalf("expected unverified claim marker appended to prompt: %q", page.Prompt)
	}
	inferred := InferredClaims(ev, page)
	if len(inferred) == 0 {
		t.Fatalf("expected soft inferred claim (500ml) to be reported for seller verification")
	}
	if !ClaimIsNegated("切勿宣称获得 FDA 认证", strings.Index("切勿宣称获得 FDA 认证", "FDA")) {
		t.Fatalf("negated claim should be recognized")
	}
}
