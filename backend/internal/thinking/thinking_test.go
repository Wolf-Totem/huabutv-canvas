package thinking

import (
	"testing"

	protocolcontract "huabutv/backend/internal/protocol"
)

func TestResolveLevelAndPresets(t *testing.T) {
	cfg, err := NormalizeConfig(&Config{Preset: "openai-gpt5"}, protocolcontract.TextWireResponses, 16384)
	if err != nil {
		t.Fatalf("NormalizeConfig preset failed: %v", err)
	}
	level, err := ResolveLevel(cfg, IntentDeep)
	if err != nil || level != LevelHigh {
		t.Fatalf("ResolveLevel(deep) = %q, %v; want high", level, err)
	}
	body := map[string]interface{}{}
	if !Write(body, Plan{Config: cfg, Level: LevelMax}, protocolcontract.TextWireChatCompletion, 16384) {
		t.Fatal("Write should report enabled=true for max")
	}
	if body["reasoning_effort"] != "xhigh" {
		t.Fatalf("expected xhigh mapping, got %#v", body)
	}
}

func TestPassbackDecodeAndReasoningWireGuard(t *testing.T) {
	passback, ok := DecodePassback(`{"wire":"claude-api","blocks":[{"type":"thinking","signature":"sig-1"}]}`)
	if !ok || passback.Wire != protocolcontract.TextWireClaude || len(passback.Blocks) != 1 {
		t.Fatalf("unexpected passback decode: %+v ok=%v", passback, ok)
	}
	if _, ok := DecodePassback("plain-signature"); ok {
		t.Fatal("plain text must not decode as passback")
	}

	msg := map[string]any{"role": "assistant"}
	rawWithTrailingSpace := "raw reasoning "
	CanonicalAssistantReasoning(msg, rawWithTrailingSpace, protocolcontract.TextWireChatCompletion, nil)
	chatConverted := map[string]interface{}{}
	AttachCanonicalReasoning(chatConverted, msg, false)
	if chatConverted["reasoning_content"] != rawWithTrailingSpace {
		t.Fatalf("expected byte-exact chat reasoning passback, got %#v", chatConverted)
	}
	claudeConverted := map[string]interface{}{}
	AttachCanonicalReasoning(claudeConverted, msg, true)
	if len(claudeConverted) != 0 {
		t.Fatalf("chat reasoning must not leak into claude wire: %#v", claudeConverted)
	}
}
