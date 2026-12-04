// Package activeloop runs the interval loop and the stream of hints of the sync while the application is on the screen.
package activeloop

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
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

// Deps are what the running loop needs. IsIgnored tells a failure that is not kept.
type Deps struct {
	Pass      Pass
	Loop      Loop
	Stream    Stream
	IsIgnored func(error) bool
}

// Running is the loop and the stream while they run, with the failures they returned.
type Running struct {
	stop      context.CancelFunc
	done      sync.WaitGroup
	mu        sync.Mutex
	failed    []error
	isIgnored func(error) bool
}

// Start starts the loop, and the stream that runs a pass over each vault a hint names, until Stop.
func Start(ctx context.Context, deps Deps) *Running {
	runCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	started := &Running{stop: stop, done: sync.WaitGroup{}, mu: sync.Mutex{}, failed: nil, isIgnored: deps.IsIgnored}
	started.done.Add(2)
	go func() {
		defer started.done.Done()
		started.record(deps.Loop.Execute(runCtx))
	}()
	go func() {
		defer started.done.Done()
		started.record(deps.Stream.Watch(runCtx, func(id domain.VaultID) {
			started.record(deps.Pass.Execute(runCtx, id))
		}))
	}()
	return started
}

// Stop stops the loop and the stream, waits until both ended, and returns the failures they kept.
func (r *Running) Stop() error {
	r.stop()
	r.done.Wait()
	return errors.Join(r.failed...)
}

func (r *Running) record(err error) {
	if r.isIgnored(err) {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.failed = append(r.failed, err)
}
