package cloudagent

import (
	"errors"
	"strings"
	"testing"

	agenttool "huabutv/backend/internal/agent/tool"
	"huabutv/backend/internal/model"
)

func TestDecodeJSONObjectRejectsInvalidAndTrailingPayloads(t *testing.T) {
	type sample struct {
		Name string `json:"name"`
	}
	var out sample
	if err := DecodeJSONObject(`{"name":"ok"}`, &out); err != nil || out.Name != "ok" {
		t.Fatalf("expected valid object decode, got out=%+v err=%v", out, err)
	}
	if err := DecodeJSONObject(`["array"]`, &out); !errors.Is(err, ErrJSONSingleObject) {
		t.Fatalf("expected ErrJSONSingleObject for array, got %v", err)
	}
	if err := DecodeJSONObject(`{"name":"ok"}{"name":"extra"}`, &out); !errors.Is(err, ErrJSONSingleObject) {
		t.Fatalf("expected ErrJSONSingleObject for trailing object, got %v", err)
	}
	if err := DecodeJSONObject(`{"unknown":1}`, &out); err == nil {
		t.Fatal("expected unknown field error")
	}
}

func TestClassifyUserFacingTaskErrorAndSanitization(t *testing.T) {
	if got := ClassifyUserFacingTaskError("sensitive_words_detected"); got != TaskErrorModerationMessage {
		t.Fatalf("moderation mismatch: %s", got)
	}
	if got := ClassifyUserFacingTaskError("dial tcp 10.0.0.1:443: i/o timeout"); got != TaskErrorNetworkMessage {
		t.Fatalf("network mismatch: %s", got)
	}
	if got := ClassifyUserFacingTaskError("upstream returned 429"); !strings.Contains(got, "繁忙") {
		t.Fatalf("429 mismatch: %s", got)
	}
	redacted := UserFacingTaskFailure(&model.Task{Type: "canvas_video", Error: "失败 task_abc12345"}, nil)
	if strings.Contains(redacted, "task_abc12345") || !strings.HasPrefix(redacted, "视频生成失败：") {
		t.Fatalf("unexpected task failure projection: %s", redacted)
	}
}

func TestActionContractForGuardsAndLayoutLane(t *testing.T) {
	if c := ActionContractFor("帮我创建一个短剧项目", ""); c.RequiredTool != agenttool.DramaProjectCreate {
		t.Fatalf("expected DramaProjectCreate, got %+v", c)
	}
	if c := ActionContractFor("能不能创建一个短剧项目？", ""); c.RequiredTool != "" {
		t.Fatalf("question should not force tool, got %+v", c)
	}
	if c := ActionContractFor("先不要创建短剧项目，聊聊思路", ""); c.RequiredTool != "" {
		t.Fatalf("negation should not force tool, got %+v", c)
	}
	if c := ActionContractFor("新增一集", "drama"); c.RequiredTool != agenttool.DramaEpisodeCreate {
		t.Fatalf("expected DramaEpisodeCreate on drama page, got %+v", c)
	}

	if lane, ok := LayoutLane("audio"); !ok || lane != "audio" {
		t.Fatalf("expected audio lane, got (%q, %v)", lane, ok)
	}
	if _, ok := LayoutLane("folder"); ok {
		t.Fatal("folder should not participate in geometric layout")
	}
}
