package channels

import (
	"context"
	"errors"
	"time"
)

// Stage 标识渠道调用管线的标准阶段，便于链路追踪与统一中间件装配。
type Stage string

const (
	StageAuth             Stage = "auth"
	StageRouteSelect      Stage = "route_select"
	StageCircuitProbe     Stage = "circuit_probe"
	StageProtocolDispatch Stage = "protocol_dispatch"
	StageMetering         Stage = "metering"
)

// Invocation 描述一次经过渠道管线的上游模型调用上下文。
type Invocation struct {
	RequestID      string
	UserID         string
	ChannelID      string
	ModelKey       string
	LogicalModelID string
	InterfaceType  string
	Modality       string
	Attempt        int
	Metadata       map[string]any
	StartedAt      time.Time
}

// Result 描述上游调用管线返回的结果摘要与计量信息。
type Result struct {
	ProviderRequestID string
	StatusCode        int
	InputTokens       int64
	OutputTokens      int64
	Duration          time.Duration
	Payload           any
}

// NextFunc 表示管线中的下一个执行环节。
type NextFunc func(ctx context.Context, inv *Invocation) (*Result, error)

// Middleware 是单个渠道调用中间件（鉴权、选路、熔断探测、协议分发或计量）。
type Middleware interface {
	Name() Stage
	Handle(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error)
}

// MiddlewareFunc 将普通函数适配为 Middleware。
type MiddlewareFunc struct {
	Stage Stage
	Fn    func(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error)
}

func (m MiddlewareFunc) Name() Stage { return m.Stage }

func (m MiddlewareFunc) Handle(ctx context.Context, inv *Invocation, next NextFunc) (*Result, error) {
	if m.Fn == nil {
		return next(ctx, inv)
	}
	return m.Fn(ctx, inv, next)
}

// Pipeline 按声明顺序串联渠道调用中间件与最终执行器。
type Pipeline struct {
	middlewares []Middleware
	terminal    NextFunc
}

// NewPipeline 创建一条新的渠道调用中间件管线。
func NewPipeline(terminal NextFunc, middlewares ...Middleware) *Pipeline {
	filtered := make([]Middleware, 0, len(middlewares))
	for _, mw := range middlewares {
		if mw != nil {
			filtered = append(filtered, mw)
		}
	}
	return &Pipeline{
		middlewares: filtered,
		terminal:    terminal,
	}
}

// Stages 返回当前管线按执行顺序排列的阶段名。
func (p *Pipeline) Stages() []Stage {
	if p == nil {
		return nil
	}
	out := make([]Stage, 0, len(p.middlewares))
	for _, mw := range p.middlewares {
		out = append(out, mw.Name())
	}
	return out
}

// Execute 依次执行所有中间件并在末尾调用 terminal。
func (p *Pipeline) Execute(ctx context.Context, inv *Invocation) (*Result, error) {
	if p == nil || p.terminal == nil {
		return nil, errors.New("channels pipeline terminal handler is nil")
	}
	if inv == nil {
		inv = &Invocation{}
	}
	if inv.StartedAt.IsZero() {
		inv.StartedAt = time.Now().UTC()
	}
	if inv.Metadata == nil {
		inv.Metadata = map[string]any{}
	}
	next := p.terminal
	for i := len(p.middlewares) - 1; i >= 0; i-- {
		mw := p.middlewares[i]
		downstream := next
		next = func(callCtx context.Context, callInv *Invocation) (*Result, error) {
			return mw.Handle(callCtx, callInv, downstream)
		}
	}
	return next(ctx, inv)
}
