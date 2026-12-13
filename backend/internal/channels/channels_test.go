package channels

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"huabutv/backend/internal/model"
	"huabutv/backend/internal/outbound"
)

func TestPipelineExecutionOrderAndShortCircuit(t *testing.T) {
	trace := []string{}
	p := NewPipeline(
		func(ctx context.Context, inv *Invocation) (*Result, error) {
			trace = append(trace, "terminal:"+inv.ChannelID)
			return &Result{ProviderRequestID: "req-1", StatusCode: 200}, nil
		},
		MiddlewareFunc{
			Stage: StageAuth,
			Fn: func(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error) {
				trace = append(trace, "auth:before")
				res, err := next(ctx, inv)
				trace = append(trace, "auth:after")
				return res, err
			},
		},
		MiddlewareFunc{
			Stage: StageRouteSelect,
			Fn: func(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error) {
				trace = append(trace, "route:select")
				inv.ChannelID = "ch-primary"
				return next(ctx, inv)
			},
		},
		MiddlewareFunc{
			Stage: StageMetering,
			Fn: func(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error) {
				res, err := next(ctx, inv)
				trace = append(trace, "metering:done")
				return res, err
			},
		},
	)

	if want := []Stage{StageAuth, StageRouteSelect, StageMetering}; !reflect.DeepEqual(p.Stages(), want) {
		t.Fatalf("Stages() = %v, want %v", p.Stages(), want)
	}

	res, err := p.Execute(context.Background(), &Invocation{ModelKey: "gpt-4o"})
	if err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if res.ProviderRequestID != "req-1" {
		t.Fatalf("unexpected result: %+v", res)
	}
	wantTrace := []string{"auth:before", "route:select", "terminal:ch-primary", "metering:done", "auth:after"}
	if !reflect.DeepEqual(trace, wantTrace) {
		t.Fatalf("trace = %v, want %v", trace, wantTrace)
	}

	// 验证熔断阶段可以提前短路
	shortCircuitErr := errors.New("circuit open")
	blocked := NewPipeline(
		func(ctx context.Context, inv *Invocation) (*Result, error) {
			t.Fatalf("terminal must not run when short-circuited")
			return nil, nil
		},
		MiddlewareFunc{
			Stage: StageCircuitProbe,
			Fn: func(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error) {
				return nil, shortCircuitErr
			},
		},
	)
	if _, err := blocked.Execute(context.Background(), nil); !errors.Is(err, shortCircuitErr) {
		t.Fatalf("expected short-circuit error, got %v", err)
	}
}

func TestChannelRulesValidationAndCatalogDigest(t *testing.T) {
	tags, err := NormalizeModelTags([]model.ChannelModelTag{
		{Text: "  推荐 ", Color: "blue"},
		{Text: "高速", Color: "green"},
	})
	if err != nil || len(tags) != 2 || tags[0].Text != "推荐" {
		t.Fatalf("NormalizeModelTags failed: tags=%+v err=%v", tags, err)
	}
	if _, err := NormalizeModelTags([]model.ChannelModelTag{{Text: "坏色", Color: "black"}}); err == nil {
		t.Fatalf("expected invalid color rejection")
	}
	if err := ValidateSortOrder(0); err != nil {
		t.Fatalf("ValidateSortOrder(0) err = %v", err)
	}
	if err := ValidateSortOrder(-1); err == nil {
		t.Fatalf("expected negative sort order rejection")
	}
	if err := ValidateSortOrder(1000000); err == nil {
		t.Fatalf("expected oversized sort order rejection")
	}

	chA := model.ModelChannel{BaseURL: "https://API.Example.com:443/v1", APIFormat: "openai", APIKey: "k1"}
	chB := model.ModelChannel{BaseURL: "https://api.example.com/v1", APIFormat: "openai", APIKey: "k2"}
	if CatalogDigest(chA) == CatalogDigest(chB) {
		t.Fatalf("CatalogDigest should differ when APIKey differs")
	}
	if !SameWebsiteConnection(chA, chB) {
		t.Fatalf("SameWebsiteConnection should normalize scheme/host/default-port and ignore APIKey")
	}

	merged := MergeWebsiteHeaders(
		[]outbound.OutboundHeader{{Name: "X-Custom", Value: "1"}, {Name: "OpenAI-Beta", Value: "old"}},
		[]outbound.OutboundHeader{{Name: "OpenAI-Beta", Value: "new"}},
	)
	if len(merged) != 2 || merged[0].Name != "X-Custom" || merged[1].Value != "new" {
		t.Fatalf("unexpected merged headers: %+v", merged)
	}
}
