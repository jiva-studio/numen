package transcribe

import (
	"context"
	"sync"
)

// runs are the transcriptions under way, by task id, and the contents being sent, by vault and hash, each with the
// channel closed when its sender is done. A claimed run is counted in wg until it ends; after close no run is
// claimed and the contexts of cancelOnClose end.
type runs struct {
	closing chan struct{}
	mu      sync.Mutex
	running map[string]bool
	sending map[string]chan struct{}
	wg      sync.WaitGroup
}

func newRuns() *runs {
	return &runs{
		closing: make(chan struct{}), mu: sync.Mutex{}, running: map[string]bool{}, sending: map[string]chan struct{}{},
		wg: sync.WaitGroup{},
	}
}

func (r *runs) claim(taskID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed() {
		return false, errClosed
	}
	if r.running[taskID] {
		return false, nil
	}
	r.running[taskID] = true
	r.wg.Add(1)
	return true, nil
}

func (r *runs) release(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, taskID)
}

func (r *runs) isRunning(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[taskID]
}

func (r *runs) cancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-r.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

func (r *runs) close() {
	r.mu.Lock()
	if !r.isClosed() {
		close(r.closing)
	}
	r.mu.Unlock()
	r.wg.Wait()
}

func (r *runs) isClosed() bool {
	select {
	case <-r.closing:
		return true
	default:
		return false
	}
}

// claimContent waits until no other run sends the content of the key, claims it, and returns the release of the
// claim.
func (r *runs) claimContent(ctx context.Context, key string) (func(), error) {
	for {
		r.mu.Lock()
		held, isHeld := r.sending[key]
		if !isHeld {
			done := make(chan struct{})
			r.sending[key] = done
			r.mu.Unlock()
			return func() {
				r.mu.Lock()
				delete(r.sending, key)
				r.mu.Unlock()
				close(done)
			}, nil
		}
		r.mu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}
