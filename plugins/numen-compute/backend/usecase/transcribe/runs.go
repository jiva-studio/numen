package transcribe

import (
	"context"
	"sync"
)

// runs tracks each task from its claim through its final report. Only the active task can read a recording.
// Closing a task's channel grants its turn. Each queue serves tasks in arrival order.
type runs struct {
	closing   chan struct{}
	mu        sync.Mutex
	claims    map[string]chan struct{}
	active    string
	requested []string
	automatic []string
	wg        sync.WaitGroup
}

func newRuns() *runs {
	return &runs{
		closing: make(chan struct{}), mu: sync.Mutex{}, claims: map[string]chan struct{}{},
		active: "", requested: nil, automatic: nil, wg: sync.WaitGroup{},
	}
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

func (r *runs) enqueue(taskID string, isUserStarted bool) <-chan struct{} {
	r.mu.Lock()
	defer r.mu.Unlock()
	turn := r.claims[taskID]
	if r.isClosed() {
		return turn
	}
	switch {
	case r.active == "":
		r.active = taskID
		close(turn)
	case isUserStarted:
		r.requested = append(r.requested, taskID)
	default:
		r.automatic = append(r.automatic, taskID)
	}
	return turn
}

func (r *runs) release(taskID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.claims, taskID)
	if r.active == taskID {
		r.startNext()
	}
	r.wg.Done()
}

func (r *runs) startNext() {
	r.active = ""
	for _, queue := range []*[]string{&r.requested, &r.automatic} {
		if len(*queue) == 0 {
			continue
		}
		r.active = (*queue)[0]
		*queue = (*queue)[1:]
		close(r.claims[r.active])
		return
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
		r.requested, r.automatic = nil, nil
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
