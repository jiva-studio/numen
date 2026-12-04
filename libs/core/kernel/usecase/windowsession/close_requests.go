package windowsession

import (
	"context"
	"sync"
	"time"
)

// closeTimeout bounds one flush for a close request. A page that has not answered by then is left
// behind, and a page with a pending user prompt counts as answered.
const closeTimeout = 3 * time.Second

// closeRequests lets the close requests that arrive while a close flush runs wait for that flush and
// share its result.
type closeRequests struct {
	mu      sync.Mutex
	current *closeAttempt
}

// closeAttempt is one flush for a close request and its result.
type closeAttempt struct {
	ready     chan struct{}
	isFlushed bool
	isFinal   bool
}

// flush runs flush for a close request, or waits for the one that runs and returns its result. Only a
// final flush closes the window, so a final request that met a keep-open flush runs its own after it.
func (r *closeRequests) flush(ctx context.Context, isFinal bool, flush func(context.Context) bool) bool {
	for {
		attempt, isOwner := r.join(isFinal)
		if isOwner {
			r.finish(attempt, runBounded(ctx, flush))
		} else {
			<-attempt.ready
		}
		if attempt.isFinal || !isFinal {
			return attempt.isFlushed
		}
	}
}

func (r *closeRequests) join(isFinal bool) (*closeAttempt, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current != nil {
		return r.current, false
	}
	r.current = &closeAttempt{ready: make(chan struct{}), isFinal: isFinal}
	return r.current, true
}

func (r *closeRequests) finish(attempt *closeAttempt, isFlushed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt.isFlushed = isFlushed
	r.current = nil
	close(attempt.ready)
}

func runBounded(ctx context.Context, flush func(context.Context) bool) bool {
	bound, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	return flush(bound)
}
