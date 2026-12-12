package protocol

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestGwayProviderCatalog(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "plugin-packages", "gway.yingce-plugin"))
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := ParsePluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	type entry struct{ label, baseURL string }
	got := map[string]entry{}
	for _, p := range pkg.Manifest.Contributes.Providers {
		got[p.ID] = entry{p.Label, p.BaseURL}
	}
	want := map[string]entry{
		"gway-chat":      {"新极途 · 文本", "https://ai.gway.dev"},
		"gway-responses": {"创无界 · Responses", "https://api.chuangwujie.com"},
		"gway-image":     {"创无界图片协议", "https://api.chuangwujie.com"},
		"gway-video":     {"创无界视频协议", "https://api.chuangwujie.com"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("provider catalog = %#v, want %#v", got, want)
	}
}

func TestGwayText(t *testing.T) {
	a := officialPackageAdapter(t, "gway.yingce-plugin", "gway-chat")
	spec, err := a.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{Model: "chat", Instructions: "system", Prompt: "hello", ProviderOptions: map[string]map[string]any{"gway-chat": {"stream": true}}}})
	if err != nil || spec.Path != "/v1/chat/completions" || spec.Auth.Type != "bearer" || a.Metadata().TextWire != TextWireChatCompletion {
		t.Fatalf("text request: %#v %v", spec, err)
	}
	b := manifestTestBody(t, spec)
	if b["stream"] != true || len(b["messages"].([]any)) != 2 {
		t.Fatalf("messages: %#v", b)
	}
	r, err := a.ParseCreate(context.Background(), []byte(`{"choices":[{"message":{"content":"answer","reasoning_content":"thought"}}],"usage":{"total_tokens":5}}`))
	if err != nil || r.Result == nil || r.Result.Text != "answer" || r.Result.Reasoning != "thought" || r.Result.Usage["total_tokens"] == nil {
		t.Fatalf("result: %#v %v", r, err)
	}
}

func TestGwayResponses(t *testing.T) {
	a := officialPackageAdapter(t, "gway.yingce-plugin", "gway-responses")
	spec, err := a.BuildCreate(context.Background(), RequestContext{Request: GenerationRequest{
		Model:        "gpt-5.2",
		Instructions: "system prompt",
		Messages: []Message{
			{Role: "system", Content: "ignored"},
			{Role: "user", Content: "hello"},
		},
		ProviderOptions: map[string]map[string]any{"gway-responses": {"stream": false, "reasoning": map[string]any{"effort": "none"}}},
	}})
	if err != nil || spec.Method != "POST" || spec.Path != "/v1/responses" || spec.Auth.Type != "bearer" || a.Metadata().TextWire != TextWireResponses {
		t.Fatalf("responses request: %#v %v", spec, err)
	}
	b := manifestTestBody(t, spec)
	if b["model"] != "gpt-5.2" || b["instructions"] != "system prompt" || len(b["input"].([]any)) != 1 {
		t.Fatalf("responses body: %#v", b)
	}
	r, err := a.ParseCreate(context.Background(), []byte(`{"id":"resp_1","output_text":"ok","reasoning":{"summary":[{"text":"plan"}]},"usage":{"total_tokens":8}}`))
	if err != nil || r.Status != StatusSucceeded || r.Result == nil || r.Result.Text != "ok" || r.Result.Reasoning != "plan" || r.Result.Usage["total_tokens"] == nil {
		t.Fatalf("responses result: %#v %v", r, err)
	}
}

func TestGwayImage(t *testing.T) {
	ctx := context.Background()
	a := officialPackageAdapter(t, "gway.yingce-plugin", "gway-image")
	req := GenerationRequest{Capability: CapabilityImage, Model: "image", Prompt: "coast"}
	for _, edit := range []bool{false, true} {
		path := "/v1/images/generations"
		if edit {
			path = "/v1/images/edits"
			req.Images = []MediaReference{{URL: "https://media.example/b.png", Order: 2}, {URL: "https://media.example/a.png", Role: "edit_source", Order: 1}}
		}
		s, err := a.BuildCreate(ctx, RequestContext{Request: req})
		if err != nil || s.Path != path || manifestTestBody(t, s)["n"] != float64(1) {
			t.Fatalf("create: %#v %v", s, err)
		}
		want := map[string]any{"model": "image", "prompt": "coast", "n": float64(1), "async": true, "response_format": "url"}
		if edit {
			want["images"] = []any{map[string]any{"image_url": "https://media.example/a.png"}, map[string]any{"image_url": "https://media.example/b.png"}}
		}
		if !reflect.DeepEqual(manifestTestBody(t, s), want) || !a.Metadata().RequiresPublicMediaURLs || s.ContentType != "application/json" || len(s.Files) != 0 || len(s.Query) != 0 {
			t.Fatalf("image request: %#v", s)
		}
		p, err := a.BuildPoll(ctx, PollContext{TaskID: "task_img", Request: req})
		if err != nil || p.Path != path+"/task_img" {
			t.Fatalf("image poll: %#v %v", p, err)
		}
	}
	for _, invalid := range []MediaReference{{URL: "https://media.example/mask", Role: "mask"}, {URL: "http://media.example/plain"}, {DataURL: "data:image/png;base64,aGk="}} {
		req.Images = []MediaReference{invalid}
		if _, err := a.BuildCreate(ctx, RequestContext{Request: req}); err == nil {
			t.Fatalf("unsupported image accepted: %#v", invalid)
		}
	}
	queued, err := a.ParseCreate(ctx, []byte(`{"id":"task_img","status":"queued"}`))
	if err != nil || queued.TaskID != "task_img" || queued.Status != StatusPending {
		t.Fatalf("queued: %#v %v", queued, err)
	}
	poll, err := a.ParsePoll(ctx, PollContext{TaskID: queued.TaskID}, []byte(`{"status":"completed","data":[{"url":"https://media.example/a.png?sig=123"}]}`))
	if err != nil || poll.Status != StatusSucceeded || poll.Result == nil || len(poll.Result.Images) != 1 || poll.Result.Images[0].URL != "https://media.example/a.png?sig=123" {
		t.Fatalf("image poll result: %#v %v", poll, err)
	}
	r, err := a.ParseCreate(ctx, []byte(`{"data":[{"url":"https://example.com/image"},{"b64_json":"aGk="}]}`))
	if err != nil || r.Status != StatusSucceeded || r.Result == nil || len(r.Result.Images) != 2 || r.Result.Images[1].DataURL != "data:image/png;base64,aGk=" {
		t.Fatalf("image result: %#v %v", r, err)
	}
}

func TestGwayVideo(t *testing.T) {
	ctx := context.Background()
	a := officialPackageAdapter(t, "gway.yingce-plugin", "gway-video")
	req := GenerationRequest{Capability: CapabilityVideo, Model: "MAGI-2", Prompt: "coast", Duration: 30, AspectRatio: "9:16", Resolution: "1080P"}
	s, err := a.BuildCreate(ctx, RequestContext{Request: req})
	if err != nil || s.Path != "/v1/videos" || s.Method != "POST" {
		t.Fatal(s, err)
	}
	want := map[string]any{"model": "MAGI-2", "prompt": "coast", "seconds": float64(30), "aspect_ratio": "9:16", "resolution": "1080p"}
	if got := manifestTestBody(t, s); !reflect.DeepEqual(got, want) {
		t.Fatalf("MAGI-2 request: %#v", got)
	}
	req.Duration = 0
	if _, err := a.BuildCreate(ctx, RequestContext{Request: req}); err == nil {
		t.Fatal("video generation accepted missing seconds")
	}
	req.Duration = 5
	req.Images = []MediaReference{{URL: "https://media.example/end", Role: "last_frame", Order: 2}, {URL: "https://media.example/start", Role: "first_frame", Order: 1}, {URL: "https://media.example/still", Role: "reference_image", Order: 3}}
	req.Videos = []MediaReference{{URL: "https://media.example/ref"}}
	req.Audios = []MediaReference{{URL: "https://media.example/music"}}
	req.ProviderOptions = map[string]map[string]any{"gway-video": {"seed": 0, "generate_audio": false, "price": 99}}
	s, err = a.BuildCreate(ctx, RequestContext{Request: req})
	if err != nil {
		t.Fatal(err)
	}
	b := manifestTestBody(t, s)
	refs := []any{
		map[string]any{"type": "image", "role": "first_frame", "source": "https://media.example/start"},
		map[string]any{"type": "image", "role": "last_frame", "source": "https://media.example/end"},
		map[string]any{"type": "image", "role": "reference", "source": "https://media.example/still"},
		map[string]any{"type": "video", "role": "reference", "source": "https://media.example/ref"},
		map[string]any{"type": "audio", "role": "reference", "source": "https://media.example/music"},
	}
	if !reflect.DeepEqual(b["references"], refs) || b["images"] != nil || b["videos"] != nil || b["audios"] != nil || b["seed"] != float64(0) || b["generate_audio"] != false || b["price"] != nil {
		t.Fatal(b)
	}
	req.Operation = "inpaint"
	req.Extra = map[string]any{"videoSeconds": "-1"}
	req.Duration = 0
	s, err = a.BuildCreate(ctx, RequestContext{Request: req})
	if err != nil || s.Path != "/v1/video/edits" || manifestTestBody(t, s)["duration"] != float64(-1) || manifestTestBody(t, s)["ratio"] != "adaptive" {
		t.Fatal(s, err)
	}
	editPoll, err := a.BuildPoll(ctx, PollContext{TaskID: "task_edit", Request: req})
	if err != nil || editPoll.Path != "/v1/video/generations/task_edit" {
		t.Fatal(editPoll, err)
	}
	c, err := a.ParseCreate(ctx, []byte(`{"id":"task_42","status":"queued"}`))
	if err != nil || c.TaskID != "task_42" || c.Status != StatusPending {
		t.Fatal(c, err)
	}
	pc := PollContext{TaskID: c.TaskID}
	p, err := a.BuildPoll(ctx, pc)
	if err != nil || p.Path != "/v1/videos/task_42" || p.Method != "GET" {
		t.Fatal(p, err)
	}
	for _, tc := range []struct {
		payload string
		status  Status
		url     string
	}{
		{`{"status":"in_progress"}`, StatusProcessing, ""},
		{`{"status":"completed"}`, StatusSucceeded, ""}, // Host waits for late media on the original task.
		{`{"status":"completed","video_url":"https://media.example/new?sig=123","metadata":{"url":"old"}}`, StatusSucceeded, "https://media.example/new?sig=123"},
		{`{"status":"completed","result_urls":["https://media.example/result"]}`, StatusSucceeded, "https://media.example/result"},
		{`{"status":"completed","metadata":{"url":"https://media.example/legacy"}}`, StatusSucceeded, "https://media.example/legacy"},
		{`{"status":"failed","error":{"message":"rejected"}}`, StatusFailed, ""},
	} {
		r, err := a.ParsePoll(ctx, pc, []byte(tc.payload))
		if err != nil || r.Status != tc.status || tc.url == "" && r.Result != nil || tc.url != "" && (r.Result == nil || len(r.Result.Videos) != 1 || r.Result.Videos[0].URL != tc.url) || tc.status == StatusFailed && r.Message != "rejected" {
			t.Fatalf("%s: %#v %v", tc.payload, r, err)
		}
	}
}
