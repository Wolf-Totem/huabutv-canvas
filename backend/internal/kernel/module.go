package kernel

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"
)

// SelfCheckSeverity 表示启动自检发现的问题级别。
type SelfCheckSeverity string

const (
	SelfCheckSeverityError SelfCheckSeverity = "error"
	SelfCheckSeverityWarn  SelfCheckSeverity = "warn"
)

// SelfCheckIssue 描述模块启动自检发现的一条非敏感诊断问题。
// Target/Summary 仅允许包含表名、记录 ID、插件 ID 等安全定位信息，严禁写入明文密钥。
type SelfCheckIssue struct {
	Module   string            `json:"module"`
	Code     string            `json:"code"`
	Severity SelfCheckSeverity `json:"severity"`
	Target   string            `json:"target,omitempty"`
	Summary  string            `json:"summary"`
}

// SelfCheckReport 汇总单个模块的启动自检结果。
type SelfCheckReport struct {
	Module     string           `json:"module"`
	OK         bool             `json:"ok"`
	Checked    int              `json:"checked"`
	Issues     []SelfCheckIssue `json:"issues,omitempty"`
	DurationMs int64            `json:"durationMs"`
}

// Module 是后端统一模块内核的基础契约。
// 具体业务模块按需实现 Initializer / SelfChecker / WorkerStarter / Closer，避免巨型上帝接口。
type Module interface {
	Name() string
}

// Initializer 表示需要在接流量前完成初始化的模块。
type Initializer interface {
	Module
	Init(ctx context.Context) error
}

// SelfChecker 表示支持启动自检（如密文验签、插件完整性检查）的模块。
type SelfChecker interface {
	Module
	SelfCheck(ctx context.Context) SelfCheckReport
}

// WorkerStarter 表示需要拉起后台协程的模块。
type WorkerStarter interface {
	Module
	StartWorkers(ctx context.Context)
}

// Closer 表示需要优雅关闭释放资源的模块（按注册逆序关闭）。
type Closer interface {
	Module
	Close() error
}

// FuncSelfCheckModule 用于把轻量自检函数快速注册为标准自检模块。
type FuncSelfCheckModule struct {
	ModuleName string
	Check      func(ctx context.Context) SelfCheckReport
}

func (m FuncSelfCheckModule) Name() string { return m.ModuleName }

func (m FuncSelfCheckModule) SelfCheck(ctx context.Context) SelfCheckReport {
	if m.Check == nil {
		return SelfCheckReport{Module: m.ModuleName, OK: true}
	}
	report := m.Check(ctx)
	if report.Module == "" {
		report.Module = m.ModuleName
	}
	return report
}

// ModuleHost 负责按确定顺序托管后端模块的注册、初始化、自检、后台协程启动与逆序关闭。
type ModuleHost struct {
	mu      sync.RWMutex
	order   []string
	modules map[string]Module
}

func NewModuleHost() *ModuleHost {
	return &ModuleHost{
		modules: make(map[string]Module),
	}
}

func (h *ModuleHost) Register(items ...Module) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, item := range items {
		if item == nil {
			return fmt.Errorf("cannot register nil module")
		}
		name := strings.TrimSpace(item.Name())
		if name == "" {
			return fmt.Errorf("cannot register module with empty name")
		}
		if _, exists := h.modules[name]; exists {
			return fmt.Errorf("module %q already registered", name)
		}
		h.order = append(h.order, name)
		h.modules[name] = item
	}
	return nil
}

func (h *ModuleHost) Names() []string {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]string, len(h.order))
	copy(out, h.order)
	return out
}

func (h *ModuleHost) snapshot() []Module {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]Module, 0, len(h.order))
	for _, name := range h.order {
		out = append(out, h.modules[name])
	}
	return out
}

func (h *ModuleHost) InitAll(ctx context.Context) error {
	for _, mod := range h.snapshot() {
		initializer, ok := mod.(Initializer)
		if !ok {
			continue
		}
		if err := initializer.Init(ctx); err != nil {
			return fmt.Errorf("init module %s: %w", mod.Name(), err)
		}
	}
	return nil
}

func (h *ModuleHost) SelfCheckAll(ctx context.Context) []SelfCheckReport {
	mods := h.snapshot()
	reports := make([]SelfCheckReport, 0, len(mods))
	for _, mod := range mods {
		checker, ok := mod.(SelfChecker)
		if !ok {
			continue
		}
		started := time.Now()
		report := checker.SelfCheck(ctx)
		if report.Module == "" {
			report.Module = mod.Name()
		}
		if report.DurationMs == 0 {
			report.DurationMs = time.Since(started).Milliseconds()
		}
		reports = append(reports, report)
	}
	return reports
}

func (h *ModuleHost) StartWorkersAll(ctx context.Context) {
	for _, mod := range h.snapshot() {
		if starter, ok := mod.(WorkerStarter); ok {
			starter.StartWorkers(ctx)
		}
	}
}

func (h *ModuleHost) CloseAll() error {
	mods := h.snapshot()
	var firstErr error
	for i := len(mods) - 1; i >= 0; i-- {
		closer, ok := mods[i].(Closer)
		if !ok {
			continue
		}
		if err := closer.Close(); err != nil && firstErr == nil {
			firstErr = fmt.Errorf("close module %s: %w", mods[i].Name(), err)
		}
	}
	return firstErr
}
