package sourcebridge

import (
	"context"
	"sync"
	"sync/atomic"
	"time"
)

// retryGap is how long a source whose description could not be read waits before a use of it reads it again.
var retryGap = 10 * time.Second

// retry reads the description of a source again in the background after a read that failed, since what failed, such
// as the plugin of a connection that could not start yet, may have passed. One read runs at a time, and the next
// starts no sooner than retryGap after the read that failed. Its life is the context of every read in the background,
// and ends when it stops.
type retry struct {
	isFailed  atomic.Bool
	isRunning atomic.Bool
	dueAt     atomic.Int64

	mu        sync.Mutex
	isStopped bool
	runs      sync.WaitGroup
	life      context.Context
	end       context.CancelFunc
}

func newRetry() *retry {
	life, end := context.WithCancel(context.Background())
	return &retry{life: life, end: end}
}

// record takes the outcome of a read: a failure makes the next read due after retryGap, a success none.
func (r *retry) record(err error) {
	if r == nil {
		return
	}
	if err != nil {
		r.dueAt.Store(time.Now().Add(retryGap).UnixNano())
	}
	r.isFailed.Store(err != nil)
}

// runIfDue starts read in the background where the last read failed and the next is due.
func (r *retry) runIfDue(read func()) {
	if r == nil || !r.isFailed.Load() || time.Now().UnixNano() < r.dueAt.Load() || !r.isRunning.CompareAndSwap(false, true) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isStopped {
		r.isRunning.Store(false)
		return
	}
	r.runs.Go(func() {
		defer r.isRunning.Store(false)
		read()
	})
}

// getLife is the context of the reads in the background.
func (r *retry) getLife() context.Context {
	if r == nil {
		return context.Background()
	}
	return r.life
}

// stop ends the reads in the background and waits for a read started again to return.
func (r *retry) stop() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.isStopped = true
	r.mu.Unlock()
	r.end()
	r.runs.Wait()
}
