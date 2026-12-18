// Package readstate holds the outcome of the reads of a value from a plugin, the handler notified of it, and the read
// again on a use after a read that failed.
package readstate

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// Clock reads the time used to decide when a failed read can be retried.
type Clock interface {
	Now() time.Time
}

// Reads keeps the outcome of the last read and passes each outcome to its handler. After a read that failed, the
// first use after the gap runs the read again in the background, since what failed may have passed; one read runs at
// a time. A read that succeeds ends that until the next failure, and Stop ends it for good, cancels the contexts bound
// to it and waits for the read it started.
type Reads struct {
	gap       time.Duration
	clock     Clock
	retryAt   atomic.Pointer[time.Time]
	isRunning atomic.Bool

	mu     sync.Mutex
	handle func(error)
	last   error
	isRead bool

	runMu     sync.Mutex
	isStopped bool
	stopped   chan struct{}
	runs      sync.WaitGroup
}

// New returns reads that run again gap after each failure.
func New(clock Clock, gap time.Duration) *Reads {
	return &Reads{clock: clock, gap: gap, stopped: make(chan struct{})}
}

// SetHandler sets the handler notified of each outcome from now on.
func (r *Reads) SetHandler(fn func(error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handle = fn
}

// Watch sets the handler as SetHandler does and passes it the outcome of the last read at once, if there was one.
func (r *Reads) Watch(fn func(error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.handle = fn
	if r.isRead {
		fn(r.last)
	}
}

// Record keeps the outcome of a read and notifies the handler.
func (r *Reads) Record(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.last, r.isRead = err, true
	if err == nil {
		r.retryAt.Store(nil)
	} else {
		due := r.clock.Now().Add(r.gap)
		r.retryAt.Store(&due)
	}
	if r.handle != nil {
		r.handle(err)
	}
}

// Forget drops a failure the last read met, as one that may no longer hold, and notifies the handler with nil.
func (r *Reads) Forget() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.last == nil {
		return
	}
	r.last, r.isRead = nil, false
	r.retryAt.Store(nil)
	if r.handle != nil {
		r.handle(nil)
	}
}

// RunIfDue starts read in the background where the last read failed and its gap has passed.
func (r *Reads) RunIfDue(read func()) {
	due := r.retryAt.Load()
	if due == nil || r.clock.Now().Before(*due) || !r.isRunning.CompareAndSwap(false, true) {
		return
	}
	r.runMu.Lock()
	defer r.runMu.Unlock()
	if r.isStopped || r.retryAt.Load() != due {
		r.isRunning.Store(false)
		return
	}
	r.runs.Go(func() {
		defer r.isRunning.Store(false)
		read()
	})
}

// Bind cancels ctx through cancel when the reads stop first.
func (r *Reads) Bind(ctx context.Context, cancel context.CancelFunc) {
	go func() {
		select {
		case <-r.stopped:
			cancel()
		case <-ctx.Done():
		}
	}()
}

// Stop runs no read again, cancels the bound contexts and waits for the read it started to return.
func (r *Reads) Stop() {
	r.runMu.Lock()
	if !r.isStopped {
		r.isStopped = true
		close(r.stopped)
	}
	r.runMu.Unlock()
	r.runs.Wait()
}
