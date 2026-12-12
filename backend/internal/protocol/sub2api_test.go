package protocol

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestSub2APIProviderCatalog(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "plugin-packages", "sub2api.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, p := range pkg.Manifest.Contributes.Providers {
		got[p.ID] = p.Label
	}
	want := map[string]string{
		"sub2api-chat":      "Sub2API · OpenAI Chat",
		"sub2api-responses": "Sub2API · OpenAI Responses",
		"sub2api-claude":    "Sub2API · Anthropic Claude",
		"sub2api-gemini":    "Sub2API · Google Gemini",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("sub2api provider catalog = %#v, want %#v", got, want)
	}
}

func TestSub2APIProtocolsBuildCreate(t *testing.T) {
	ctx := context.Background()

	chat := officialPackageAdapter(t, "sub2api.yingce-plugin", "sub2api-chat")
	spec, err := chat.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "gpt-5", Prompt: "hi"}})
	if err != nil || spec.Path != "/v1/chat/completions" || spec.Auth.Type != "bearer" {
		t.Fatalf("sub2api-chat: %#v %v", spec, err)
	}

	resp := officialPackageAdapter(t, "sub2api.yingce-plugin", "sub2api-responses")
	spec, err = resp.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "gpt-5", Messages: []Message{{Role: "user", Content: "hi"}}}})
	if err != nil || spec.Path != "/v1/responses" || spec.Auth.Type != "bearer" {
		t.Fatalf("sub2api-responses: %#v %v", spec, err)
	}

	claude := officialPackageAdapter(t, "sub2api.yingce-plugin", "sub2api-claude")
	spec, err = claude.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Model: "claude-sonnet-4-5", Messages: []Message{{Role: "user", Content: "hi"}}}})
	if err != nil || spec.Path != "/v1/messages" || spec.Auth.Type != "anthropic" {
		t.Fatalf("sub2api-claude: %#v %v", spec, err)
	}

	gemini := officialPackageAdapter(t, "sub2api.yingce-plugin", "sub2api-gemini")
	spec, err = gemini.BuildCreate(ctx, RequestContext{Request: GenerationRequest{Capability: CapabilityText, Model: "gemini-2.5-pro", Messages: []Message{{Role: "user", Content: "hi"}}}})
	if err != nil || spec.Path != "/v1beta/models/gemini-2.5-pro:generateContent" || spec.Auth.Type != "google-api-key" {
		t.Fatalf("sub2api-gemini: %#v %v", spec, err)
	}
}
