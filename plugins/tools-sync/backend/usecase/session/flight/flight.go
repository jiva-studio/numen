// Package flight shares one call among the callers of the same moment: the call runs while one of them waits and is
// canceled when the last one stops waiting.
package flight

import (
	"context"
	"sync"
)

// Flight is one call that callers join and wait for.
type Flight[T any] struct {
	mu        sync.Mutex
	callers   int
	isStopped bool
	cancel    context.CancelFunc
	done      chan struct{}
	value     T
	err       error
}

// Start runs call on a context that keeps the values of ctx and ends when the last caller stops waiting. Nobody waits
// for it before the first Join.
func Start[T any](ctx context.Context, call func(ctx context.Context) (T, error)) *Flight[T] {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	var none T
	f := &Flight[T]{mu: sync.Mutex{}, callers: 0, isStopped: false, cancel: cancel, done: make(chan struct{}), value: none, err: nil}
	go func() {
		defer cancel()
		f.value, f.err = call(runCtx)
		close(f.done)
	}()
	return f
}

// Join adds a caller, and reports false for a call that ended or that every caller left, which a caller starts again.
func (f *Flight[T]) Join() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.isStopped || f.isDone() {
		return false
	}
	f.callers++
	return true
}

// Wait returns the answer of the call, or the error of ctx when it ends first. The caller stops waiting either way.
func (f *Flight[T]) Wait(ctx context.Context) (T, error) {
	select {
	case <-f.done:
		f.leave()
		return f.value, f.err
	case <-ctx.Done():
		f.leave()
		var none T
		return none, ctx.Err()
	}
}

func (f *Flight[T]) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.callers--
	if f.callers == 0 && !f.isDone() {
		f.isStopped = true
		f.cancel()
	}
}

func (f *Flight[T]) isDone() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}
