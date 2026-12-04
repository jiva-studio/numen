package index

import (
	"context"
	"sync"
)

// State is the revision and readiness that a watcher receives.
type State struct {
	Revision uint64
	IsReady  bool
}

// Revision counts the changes of the index and tells its watchers of each.
type Revision struct {
	mu       sync.Mutex
	number   uint64
	isReady  bool
	changed  chan struct{}
	onChange func()
}

// NewRevision returns revision zero of an index that is not ready. onChange, when set, runs after
// each change made once the index is ready.
func NewRevision(onChange func()) *Revision {
	return &Revision{mu: sync.Mutex{}, number: 0, isReady: false, changed: make(chan struct{}), onChange: onChange}
}

// Bump records a change of the index.
func (r *Revision) Bump() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.bump()
}

// MarkReady marks the index ready and records the change, and reports whether it was not ready before.
func (r *Revision) MarkReady() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isReady {
		return false
	}
	r.isReady = true
	r.bump()
	return true
}

// GetState returns the revision and the readiness now.
func (r *Revision) GetState() State {
	r.mu.Lock()
	defer r.mu.Unlock()
	return State{Revision: r.number, IsReady: r.isReady}
}

// Watch sends the state once at the start and after each change of the index, until ctx is done.
// A reader that is slow gets the latest state, not each one in between.
func (r *Revision) Watch(ctx context.Context, send func(State) error) error {
	for {
		r.mu.Lock()
		state, changed := State{Revision: r.number, IsReady: r.isReady}, r.changed
		r.mu.Unlock()
		if err := send(state); err != nil {
			return err
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil
		}
	}
}

func (r *Revision) bump() {
	r.number++
	close(r.changed)
	r.changed = make(chan struct{})
	if r.isReady && r.onChange != nil {
		r.onChange()
	}
}
