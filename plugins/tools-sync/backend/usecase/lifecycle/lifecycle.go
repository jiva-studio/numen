// Package lifecycle keeps the sync of a phone to the time the application is on the screen.
package lifecycle

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

// Pass is one pass over one vault.
type Pass interface {
	Execute(ctx context.Context, id domain.VaultID) error
}

// Loop is the interval loop over the connected vaults. It runs until its context ends.
type Loop interface {
	Execute(ctx context.Context) error
}

// Stream is the stream of hints of the server. Watch returns when its context ends, and calls changed with
// the vault each hint names.
type Stream interface {
	Watch(ctx context.Context, changed func(domain.VaultID)) error
}

// FinalPass passes over every connected vault within a grace time and returns when every pass has ended.
type FinalPass interface {
	Execute(ctx context.Context) error
}

// Deps are what the use case needs.
type Deps struct {
	Pass          Pass
	Loop          Loop
	Stream        Stream
	FinalPass     FinalPass
	IsUnreachable func(error) bool
}

// Lifecycle starts and stops the loops of the sync as the application comes to the screen and leaves it.
type Lifecycle struct {
	deps Deps

	mu        sync.Mutex
	running   *activeLoop
	isFlushed bool
	isClosed  bool
}

// activeLoop is the loop and the stream while the application is on the screen.
type activeLoop struct {
	cancel context.CancelFunc
	done   sync.WaitGroup
	mu     sync.Mutex
	failed []error
}

func (r *activeLoop) stop() error {
	r.cancel()
	r.done.Wait()
	return errors.Join(r.failed...)
}

func (r *activeLoop) record(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = append(r.failed, err)
}

// NewLifecycle returns the use case over the dependencies.
func NewLifecycle(deps Deps) *Lifecycle {
	return &Lifecycle{deps: deps, mu: sync.Mutex{}, running: nil, isFlushed: false, isClosed: false}
}

// Resume starts the loop, which passes over every connected vault at once, and the stream. A second call
// while they run does nothing.
func (u *Lifecycle) Resume(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.running != nil || u.isClosed {
		return nil
	}
	runCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	started := &activeLoop{cancel: stop, done: sync.WaitGroup{}, mu: sync.Mutex{}, failed: nil}
	started.done.Add(2)
	go func() {
		defer started.done.Done()
		u.recordFailure(started, u.deps.Loop.Execute(runCtx))
	}()
	go func() {
		defer started.done.Done()
		u.recordFailure(started, u.deps.Stream.Watch(runCtx, func(id domain.VaultID) {
			u.recordFailure(started, u.deps.Pass.Execute(runCtx, id))
		}))
	}()
	u.running, u.isFlushed = started, false
	return nil
}

// Suspend stops the loop and the stream, and then runs the final pass over every connected vault. A second call
// while they are stopped does nothing. It returns when nothing of the sync runs.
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

// Close stops the loop and the stream without a last pass, for a session that ends. A later Suspend does nothing.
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

func (u *Lifecycle) recordFailure(running *activeLoop, err error) {
	if err == nil || errors.Is(err, context.Canceled) || u.deps.IsUnreachable(err) ||
		errors.Is(err, sessiondomain.ErrUnreachable) || errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		return
	}
	running.record(err)
}
