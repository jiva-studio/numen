package transcribe

import (
	"context"
	"sync"
)

// runs are the claims of the transcriptions under way: of a run by its task id, and of the bytes a run sends by
// their vault and hash. The channel of a claim is closed at its release. A claimed run is counted in wg until it
// ends; after close no run is claimed and the contexts of cancelOnClose end.
type runs struct {
	closing chan struct{}
	mu      sync.Mutex
	claims  map[string]chan struct{}
	wg      sync.WaitGroup
}

func newRuns() *runs {
	return &runs{closing: make(chan struct{}), mu: sync.Mutex{}, claims: map[string]chan struct{}{}, wg: sync.WaitGroup{}}
}

func (r *runs) claim(taskID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed() {
		// gomutants:disable-next-line RETURN_TRUE reason="the one caller returns the error before it reads whether the run was claimed"
		return false, errClosed
	}
	if _, isHeld := r.claims[taskID]; isHeld {
		return false, nil
	}
	r.claims[taskID] = make(chan struct{})
	r.wg.Add(1)
	return true, nil
}

func (r *runs) claimContent(ctx context.Context, key string) (func(), error) {
	for {
		r.mu.Lock()
		held, isHeld := r.claims[key]
		if !isHeld {
			r.claims[key] = make(chan struct{})
			r.mu.Unlock()
			return func() { r.release(key) }, nil
		}
		r.mu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (r *runs) release(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if held, isHeld := r.claims[key]; isHeld {
		close(held)
		delete(r.claims, key)
	}
}

func (r *runs) isRunning(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, isHeld := r.claims[taskID]
	return isHeld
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
