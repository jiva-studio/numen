package signin

import (
	"context"
	"sync"

	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
)

type flight[T any] struct {
	mu        sync.Mutex
	callers   int
	isStopped bool
	cancel    context.CancelFunc
	done      chan struct{}
	value     T
	err       error
}

func startFlight[T any](ctx context.Context, call func(ctx context.Context) (T, error)) *flight[T] {
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	var none T
	f := &flight[T]{mu: sync.Mutex{}, callers: 0, isStopped: false, cancel: cancel, done: make(chan struct{}), value: none, err: nil}
	go func() {
		defer cancel()
		f.value, f.err = call(runCtx)
		close(f.done)
	}()
	return f
}

func (f *flight[T]) join() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.isStopped || f.isDone() {
		return false
	}
	f.callers++
	return true
}

func (f *flight[T]) wait(ctx context.Context) (T, error) {
	select {
	case <-f.done:
		f.leave()
		return f.value, f.err
	case <-ctx.Done():
		if f.leave() {
			<-f.done
		}
		var none T
		return none, ctx.Err()
	}
}

func (f *flight[T]) leave() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.callers--
	if f.callers == 0 && !f.isDone() {
		f.isStopped = true
		f.cancel()
		return true
	}
	return false
}

func (f *flight[T]) isDone() bool {
	select {
	case <-f.done:
		return true
	default:
		return false
	}
}

// sessionCall is a sign-in that callers of the same moment share.
type sessionCall interface {
	join() bool
	wait(ctx context.Context) (domain.Session, error)
}
