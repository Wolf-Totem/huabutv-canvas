package drama

import (
	"testing"

	"huabutv/backend/internal/model"
)

func TestLooksResolutionAndAppearanceFallback(t *testing.T) {
	base := model.DramaCast{ID: "char-1", Kind: "character", Name: "林清", Appearance: "素衣长发", Description: "女主"}
	look1 := model.DramaCast{ID: "look-1", Kind: "character", ParentID: "char-1", LookName: "战甲装", LookFromChapter: 3, LookToChapter: 5, Appearance: "银白轻甲"}
	look2 := model.DramaCast{ID: "look-2", Kind: "character", ParentID: "char-1", LookName: "常服", LookFromChapter: 1, LookToChapter: 2}
	casts := []model.DramaCast{base, look1, look2}

	looks := LooksForCharacter(casts, "char-1")
	if len(looks) != 2 {
		t.Fatalf("LooksForCharacter len = %d, want 2", len(looks))
	}
	if BaseCharacterID(look1) != "char-1" || BaseCharacterID(base) != "char-1" {
		t.Fatalf("BaseCharacterID mismatch")
	}
	if got := ResolveShotLook(base, looks, "战甲装", []int{1}); got != "look-1" {
		t.Fatalf("explicit look = %q, want look-1", got)
	}
	if got := ResolveShotLook(base, looks, "", []int{4}); got != "look-1" {
		t.Fatalf("chapter default look = %q, want look-1", got)
	}
	if got := LookAppearance(base, look1); got != "银白轻甲" {
		t.Fatalf("LookAppearance(look1) = %q", got)
	}
	if got := LookAppearance(base, look2); got != "素衣长发" {
		t.Fatalf("LookAppearance fallback = %q", got)
	}
}

func TestComputeNextActionPriorities(t *testing.T) {
	if res := ComputeNextAction(NextActionSnapshot{ProductionStatus: model.DramaStatusDraft}); res.Action != NextActionStart {
		t.Fatalf("draft action = %q, want start", res.Action)
	}
	if res := ComputeNextAction(NextActionSnapshot{
		ProductionStatus:  model.DramaStatusPaused,
		PauseReason:       "达到预算上限",
		BudgetPauseReason: "达到预算上限",
	}); res.Action != NextActionBlocked {
		t.Fatalf("budget paused action = %q, want blocked", res.Action)
	}
	res := ComputeNextAction(NextActionSnapshot{
		ProductionStatus: model.DramaStatusRunning,
		Episodes:         []NextActionEpisode{{ID: "ep-2", Number: 2, AwaitingMedia: true}},
	})
	if res.Action != NextActionReleaseMedia || !res.RequiresConfirmation || res.NextEpisodeID != "ep-2" || res.NextEpisodeNumber != 2 {
		t.Fatalf("release media mismatch: %+v", res)
	}
	finalRes := ComputeNextAction(NextActionSnapshot{
		ProductionStatus: model.DramaStatusRunning,
		Episodes:         []NextActionEpisode{{ID: "ep-1", Number: 1, Stage: model.DramaEpisodeRender}},
	})
	if finalRes.Action != NextActionEditFinal || finalRes.NextEpisodeID != "ep-1" {
		t.Fatalf("edit final mismatch: %+v", finalRes)
	}
}
