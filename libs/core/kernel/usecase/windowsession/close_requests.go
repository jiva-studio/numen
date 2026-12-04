package windowsession

import (
	"context"
	"sync"
	"time"
)

// closeTimeout bounds one flush for a close request. A page that has not answered by then is left
// behind, and a page with a pending user prompt counts as answered.
const closeTimeout = 3 * time.Second

// CloseRequests lets the close requests that arrive while a close flush runs wait for that flush and
// share its result. Only a final flush closes the window, so a final request that met a keep-open flush
// runs its own after it. The zero value has no flush running.
type CloseRequests struct {
	mu      sync.Mutex
	current *closeAttempt
}

// closeAttempt is one flush for a close request and its result.
type closeAttempt struct {
	ready     chan struct{}
	isFlushed bool
	isFinal   bool
}

func (r *CloseRequests) flush(ctx context.Context, isFinal bool, flush func(context.Context) bool) bool {
	for {
		attempt, isOwner := r.join(isFinal)
		if isOwner {
			r.runFlush(ctx, attempt, flush)
		} else {
			<-attempt.ready
		}
		if attempt.isFinal || !isFinal {
			return attempt.isFlushed
		}
	}
}

func (r *CloseRequests) join(isFinal bool) (*closeAttempt, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.current != nil {
		return r.current, false
	}
	r.current = &closeAttempt{ready: make(chan struct{}), isFinal: isFinal}
	return r.current, true
}

func (r *CloseRequests) finish(attempt *closeAttempt, isFlushed bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	attempt.isFlushed = isFlushed
	r.current = nil
	close(attempt.ready)
}

func (r *CloseRequests) runFlush(ctx context.Context, attempt *closeAttempt, flush func(context.Context) bool) {
	isFlushed := false
	defer func() { r.finish(attempt, isFlushed) }()
	bound, cancel := context.WithTimeout(ctx, closeTimeout)
	defer cancel()
	isFlushed = flush(bound)
}
