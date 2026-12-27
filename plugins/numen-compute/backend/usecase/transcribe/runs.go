package transcribe

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/recordingqueue"
)

var errClosed = errors.New("the transcriptions are closed")

// runs serializes version checks and transcriptions. Close waits for every claim and preliminary check.
type runs struct {
	closing chan struct{}
	mu      sync.Mutex
	queue   *recordingqueue.Queue[chan struct{}]
	wg      sync.WaitGroup
}

func newRuns() *runs {
	return &runs{
		closing: make(chan struct{}), mu: sync.Mutex{}, queue: recordingqueue.New[chan struct{}](), wg: sync.WaitGroup{},
	}
}

func (r *runs) isRunning(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.queue.IsRunning(taskID)
}

func (r *runs) claim(taskID string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed() {
		// gomutants:disable-next-line RETURN_TRUE reason="the one caller returns the error before it reads whether the run was claimed"
		return false, errClosed
	}
	if !r.queue.Claim(taskID) {
		return false, nil
	}
	r.wg.Add(1)
	return true, nil
}

func (r *runs) reserveCheck() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed() || !r.queue.Reserve() {
		return false
	}
	r.wg.Add(1)
	return true
}

func (r *runs) releaseCheck() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.startNext()
	r.wg.Done()
}

func (r *runs) start(ctx context.Context, taskID string, isUserStarted bool, run, notifyEnd func(context.Context)) {
	turn := make(chan struct{})
	r.mu.Lock()
	if !r.isClosed() && r.queue.Enqueue(turn, isUserStarted) {
		close(turn)
	}
	r.mu.Unlock()
	go func() {
		defer r.wg.Done()
		defer notifyEnd(ctx)
		select {
		case <-turn:
			defer r.releaseClaim(taskID, true)
		case <-r.closing:
			defer r.releaseClaim(taskID, false)
		}
		runCtx, cancel := r.cancelOnClose(ctx)
		defer cancel()
		run(runCtx)
	}()
}

func (r *runs) cancelClaim(taskID string) {
	defer r.wg.Done()
	r.releaseClaim(taskID, false)
}

func (r *runs) releaseClaim(taskID string, hasTurn bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.queue.Release(taskID)
	if hasTurn {
		r.startNext()
	}
}

func (r *runs) startNext() {
	if next, ok := r.queue.Next(); ok {
		close(next)
	}
}

func (r *runs) cancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(ctx)
	if r.isClosed() {
		cancel()
		return ctx, cancel
	}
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
		r.queue.ClearWaiting()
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
