// Package lifecycle keeps the sync of a phone to the time the application is on the screen.
package lifecycle

import (
	"context"
	"errors"
	"sync"

	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

// Loop is background work of the sync: the interval loop over the connected vaults, the stream of hints, the sign-in. It
// runs until its context ends.
type Loop interface {
	Execute(ctx context.Context) error
}

// FinalPass passes over every connected vault within a grace time and returns when every pass has ended.
type FinalPass interface {
	Execute(ctx context.Context) error
}

// Deps are what the use case needs. Loops are every loop of the sync by name; Report gets a loop that ended while it
// was to run.
type Deps struct {
	Loops         map[string]Loop
	FinalPass     FinalPass
	IsUnreachable func(error) bool
	Report        func(name string, err error)
}

// Lifecycle is the one owner of the loops of the sync: it starts them as the application comes to the screen and stops
// them all as it leaves it.
type Lifecycle struct {
	deps Deps

	mu        sync.Mutex
	running   *activeLoops
	isFlushed bool
	isClosed  bool
}

// activeLoops are the loops while the application is on the screen.
type activeLoops struct {
	cancel context.CancelFunc
	done   sync.WaitGroup
	mu     sync.Mutex
	failed []error
}

func (r *activeLoops) stop() error {
	r.cancel()
	r.done.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	return errors.Join(r.failed...)
}

func (r *activeLoops) record(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = append(r.failed, err)
}

// NewLifecycle returns the use case over the dependencies.
func NewLifecycle(deps Deps) *Lifecycle {
	return &Lifecycle{deps: deps, mu: sync.Mutex{}, running: nil, isFlushed: false, isClosed: false}
}

// Execute runs the loops from the start of the session, as the application starts on the screen, until ctx ends, and
// then stops them without a last pass.
func (u *Lifecycle) Execute(ctx context.Context) error {
	if err := u.Resume(ctx); err != nil {
		return err
	}
	<-ctx.Done()
	return errors.Join(ctx.Err(), u.Close())
}

// Resume starts every loop; the loop over the vaults passes over every connected vault at once. A second call while
// they run does nothing.
func (u *Lifecycle) Resume(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.running != nil || u.isClosed {
		return nil
	}
	runCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	started := &activeLoops{cancel: stop, done: sync.WaitGroup{}, mu: sync.Mutex{}, failed: nil}
	for name, loop := range u.deps.Loops {
		started.done.Go(func() {
			err := loop.Execute(runCtx)
			if runCtx.Err() == nil && u.deps.Report != nil {
				u.deps.Report(name, err)
			}
			u.recordFailure(started, err)
		})
	}
	u.running, u.isFlushed = started, false
	return nil
}

// Suspend stops every loop, and then runs the final pass over every connected vault. A second call while they are
// stopped does nothing. It returns when nothing of the sync runs.
func (u *Lifecycle) Suspend(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	var stopped error
	if u.running != nil {
		stopped = u.running.stop()
		u.running = nil
	} else if u.isFlushed {
		return nil
	}
	u.isFlushed = true
	return errors.Join(stopped, u.deps.FinalPass.Execute(context.WithoutCancel(ctx)))
}

// Close stops every loop without a last pass, for a session that ends. A later Suspend or Resume does nothing.
func (u *Lifecycle) Close() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.isFlushed, u.isClosed = true, true
	if u.running == nil {
		return nil
	}
	failed := u.running.stop()
	u.running = nil
	return failed
}

func (u *Lifecycle) recordFailure(running *activeLoops, err error) {
	if err == nil || errors.Is(err, context.Canceled) || u.deps.IsUnreachable(err) ||
		errors.Is(err, sessiondomain.ErrUnreachable) || errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		return
	}
	running.record(err)
}
