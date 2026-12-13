package kernel

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type stubLifecycleModule struct {
	name     string
	events   *[]string
	initErr  error
	closeErr error
	check    SelfCheckReport
	hasCheck bool
}

func (m *stubLifecycleModule) Name() string { return m.name }

func (m *stubLifecycleModule) Init(ctx context.Context) error {
	*m.events = append(*m.events, "init:"+m.name)
	return m.initErr
}

func (m *stubLifecycleModule) SelfCheck(ctx context.Context) SelfCheckReport {
	*m.events = append(*m.events, "check:"+m.name)
	if m.hasCheck {
		return m.check
	}
	return SelfCheckReport{Module: m.name, OK: true, Checked: 1}
}

func (m *stubLifecycleModule) StartWorkers(ctx context.Context) {
	*m.events = append(*m.events, "worker:"+m.name)
}

func (m *stubLifecycleModule) Close() error {
	*m.events = append(*m.events, "close:"+m.name)
	return m.closeErr
}

func TestModuleHostLifecycleOrderAndReverseClose(t *testing.T) {
	host := NewModuleHost()
	var events []string
	m1 := &stubLifecycleModule{name: "alpha", events: &events}
	m2 := &stubLifecycleModule{
		name:     "beta",
		events:   &events,
		hasCheck: true,
		check: SelfCheckReport{
			OK:      false,
			Checked: 3,
			Issues:  []SelfCheckIssue{{Module: "beta", Code: "bad_key", Severity: SelfCheckSeverityError, Target: "row:1", Summary: "decrypt failed"}},
		},
	}

	if err := host.Register(m1, m2); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := host.Register(m1); err == nil {
		t.Fatal("expected duplicate module registration to fail")
	}
	if err := host.Register(nil); err == nil {
		t.Fatal("expected nil module registration to fail")
	}

	ctx := context.Background()
	if err := host.InitAll(ctx); err != nil {
		t.Fatalf("InitAll failed: %v", err)
	}
	reports := host.SelfCheckAll(ctx)
	if len(reports) != 2 {
		t.Fatalf("SelfCheckAll len = %d, want 2", len(reports))
	}
	if !reports[0].OK || reports[1].OK || reports[1].Module != "beta" || len(reports[1].Issues) != 1 {
		t.Fatalf("unexpected reports: %+v", reports)
	}
	host.StartWorkersAll(ctx)
	if err := host.CloseAll(); err != nil {
		t.Fatalf("CloseAll failed: %v", err)
	}

	want := []string{"init:alpha", "init:beta", "check:alpha", "check:beta", "worker:alpha", "worker:beta", "close:beta", "close:alpha"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("lifecycle order = %v, want %v", events, want)
	}
}

func TestModuleHostInitShortCircuitsOnError(t *testing.T) {
	host := NewModuleHost()
	var events []string
	boom := errors.New("boom")
	if err := host.Register(
		&stubLifecycleModule{name: "first", events: &events, initErr: boom},
		&stubLifecycleModule{name: "second", events: &events},
	); err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if err := host.InitAll(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("InitAll err = %v, want %v", err, boom)
	}
	if !reflect.DeepEqual(events, []string{"init:first"}) {
		t.Fatalf("expected second module not to init, got %v", events)
	}
}
