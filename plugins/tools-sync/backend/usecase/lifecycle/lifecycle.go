// Package lifecycle keeps the sync of a phone to the time the application is on the screen.
package lifecycle

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle/activeloop"
)

// Grace is how long Suspend waits for the last pass.
const Grace = 20 * time.Second

// Deps are what the use case needs.
type Deps struct {
	Pass          activeloop.Pass
	Loop          activeloop.Loop
	Stream        activeloop.Stream
	Host          ports.Host
	State         ports.Links
	Clock         ports.Clock
	IsUnreachable func(error) bool
}

// Lifecycle starts and stops the loops of the sync as the application comes to the screen and leaves it.
type Lifecycle struct {
	deps Deps

	mu        sync.Mutex
	running   *activeloop.Running
	isFlushed bool
	isClosed  bool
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
	u.running = activeloop.Start(ctx, activeloop.Deps{Pass: u.deps.Pass, Loop: u.deps.Loop, Stream: u.deps.Stream, IsIgnored: u.isIgnored})
	u.isFlushed = false
	return nil
}

// Suspend stops the loop and the stream, and then runs one pass over every connected vault within Grace.
// A second call while they are stopped does nothing. It returns when nothing of the sync runs.
func (u *Lifecycle) Suspend(ctx context.Context) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	var stopped error
	if u.running != nil {
		stopped = u.running.Stop()
		u.running = nil
	} else if u.isFlushed {
		return nil
	}
	u.isFlushed = true
	return errors.Join(stopped, u.flush(context.WithoutCancel(ctx)))
}

// Close stops the loop and the stream without a last pass, for a session that ends. A later Suspend does nothing.
func (u *Lifecycle) Close() error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.isFlushed, u.isClosed = true, true
	if u.running == nil {
		return nil
	}
	failed := u.running.Stop()
	u.running = nil
	return failed
}

func (u *Lifecycle) flush(ctx context.Context) error {
	ids, err := u.getConnectedIDs(ctx)
	if err != nil {
		return err
	}
	flushCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	failures := make(chan error, len(ids))
	var passes sync.WaitGroup
	for _, id := range ids {
		passes.Go(func() { failures <- u.deps.Pass.Execute(flushCtx, id) })
	}
	ended := make(chan struct{})
	go func() {
		passes.Wait()
		close(ended)
	}()
	graceCtx, endGrace := context.WithCancel(ctx)
	graced := make(chan error, 1)
	go func() { graced <- u.deps.Clock.Wait(graceCtx, Grace) }()
	var graceFailure error
	select {
	case <-ended:
		endGrace()
		if err := <-graced; !u.isIgnored(err) {
			graceFailure = err
		}
	case err := <-graced:
		endGrace()
		if !u.isIgnored(err) {
			graceFailure = err
		}
		cancel()
		<-ended
	}
	close(failures)
	return errors.Join(graceFailure, u.joinFailures(failures))
}

func (u *Lifecycle) getConnectedIDs(ctx context.Context) ([]domain.VaultID, error) {
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return nil, err
	}
	var ids []domain.VaultID
	for _, v := range vaults {
		if _, err := u.deps.State.ReadLink(ctx, v.ID); errors.Is(err, vaultlink.ErrNotConnected) {
			continue
		}
		ids = append(ids, v.ID)
	}
	return ids, nil
}

func (u *Lifecycle) isIgnored(err error) bool {
	return err == nil || errors.Is(err, context.Canceled) || u.deps.IsUnreachable(err) ||
		errors.Is(err, sessiondomain.ErrUnreachable) || errors.Is(err, subscriptiondomain.ErrWritesRefused)
}

func (u *Lifecycle) joinFailures(failures <-chan error) error {
	var joined []error
	for err := range failures {
		if u.isIgnored(err) {
			continue
		}
		joined = append(joined, err)
	}
	return errors.Join(joined...)
}
