package kernel

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
)

// SafeWorker manages background loops and async tasks with panic recovery and graceful shutdown.
type SafeWorker struct {
	mu       sync.Mutex
	wg       sync.WaitGroup
	ctx      context.Context
	cancel   context.CancelFunc
	draining atomic.Bool
}

func NewSafeWorker() *SafeWorker {
	ctx, cancel := context.WithCancel(context.Background())
	return &SafeWorker{ctx: ctx, cancel: cancel}
}

func (w *SafeWorker) GoLoop(name string, fn func(context.Context)) bool {
	w.mu.Lock()
	if w.draining.Load() {
		w.mu.Unlock()
		return false
	}
	ctx := w.ctx
	w.wg.Add(1)
	w.mu.Unlock()

	go func() {
		defer w.wg.Done()
		defer func() {
			if r := recover(); r != nil {
				slog.Error("background loop panic recovered", "loop", name, "panic", r, "stack", string(debug.Stack()))
			}
		}()
		fn(ctx)
	}()
	return true
}

func (w *SafeWorker) GoTask(name string, fn func(context.Context)) bool {
	return w.GoLoop(name, fn)
}

func (w *SafeWorker) IsDraining() bool {
	return w.draining.Load()
}

func (w *SafeWorker) Shutdown(ctx context.Context) error {
	w.mu.Lock()
	w.draining.Store(true)
	w.cancel()
	w.mu.Unlock()

	done := make(chan struct{})
	go func() {
		w.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
