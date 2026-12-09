// Package watchchanges keeps the stream of change hints open and wakes the sync of each vault a hint names.
package watchchanges

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	retryWait        = 3 * time.Second
	longestRetryWait = 2 * time.Minute
	silenceBeats     = 3
	minHeartbeat     = time.Second
)

// Deps are the ports WatchChanges needs.
type Deps struct {
	Hints   ports.Hints
	SignIns ports.SignIns
	Host    ports.Host
	Links   ports.Links
	Waker   ports.Waker
	Clock   ports.Clock
	Jitter  ports.Jitter
}

// WatchChanges reads the stream of hints until its context ends.
type WatchChanges struct {
	deps Deps
}

// NewWatchChanges returns the use case over deps.
func NewWatchChanges(deps Deps) *WatchChanges { return &WatchChanges{deps: deps} }

// Execute opens the stream, wakes the vaults it names and opens it again after each end, until ctx ends. An open
// refused because the server needs another version, the device was revoked, it holds no identity, the person did not
// choose Numen Sync or the server refused the session the open signed in for is not tried again before the next sign-in
// that succeeds. It writes nothing and raises no health item:
// a stream that does not work only costs the speed, the sign-in reports those refusals, and the pass at the interval
// reports a server that is away.
func (u *WatchChanges) Execute(ctx context.Context) error {
	wait := retryWait
	for {
		seen := u.deps.SignIns.CountSignIns()
		openedAt := u.deps.Clock.Now()
		openErr, closeErr := u.runOnce(ctx)
		if err := ctx.Err(); err != nil {
			return errors.Join(err, closeErr)
		}
		if isTerminal(openErr) {
			if err := waitForSignIn(ctx, u.deps.SignIns.WatchSignIn(u.countOwnSignIn(openErr, seen))); err != nil {
				return err
			}
			wait = retryWait
			continue
		}
		if openErr == nil && u.deps.Clock.Now().Sub(openedAt) >= longestRetryWait {
			wait = retryWait
		}
		limited, _ := errors.AsType[session.RateLimitedError](openErr)
		if err := u.deps.Clock.Wait(ctx, max(u.pickWait(wait), limited.RetryAfter)); err != nil {
			return err
		}
		wait = min(2*wait, longestRetryWait)
	}
}

// countOwnSignIn adds to the sign-ins seen before an open refused for want of a session the first sign-in since: the
// open made it itself before the refusal, so only a later one brings a session the open did not try.
func (u *WatchChanges) countOwnSignIn(openErr error, seen uint64) uint64 {
	if errors.Is(openErr, session.ErrUnauthenticated) && u.deps.SignIns.CountSignIns() > seen {
		return seen + 1
	}
	return seen
}

func isTerminal(err error) bool {
	return errors.As(err, new(session.DeviceRevokedError)) || errors.Is(err, session.ErrUpdateRequired) || errors.Is(err, session.ErrNoIdentity) ||
		errors.Is(err, session.ErrSyncNotChosen) || errors.Is(err, session.ErrUnauthenticated)
}

func waitForSignIn(ctx context.Context, signedIn <-chan struct{}) error {
	select {
	case <-signedIn:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (u *WatchChanges) pickWait(d time.Duration) time.Duration {
	return d/2 + u.deps.Jitter.Pick(d-d/2)
}

func (u *WatchChanges) runOnce(ctx context.Context) (openErr, closeErr error) {
	watch, err := u.deps.Hints.Watch(ctx)
	if err != nil {
		return err, nil
	}
	defer func() { closeErr = watch.Close() }()
	u.read(ctx, watch)
	return nil, nil
}

type hintResult struct {
	event ports.HintEvent
	err   error
}

func (u *WatchChanges) read(ctx context.Context, watch ports.Watch) {
	readCtx, stop := context.WithCancel(ctx)
	var group sync.WaitGroup
	defer func() {
		stop()
		group.Wait()
	}()
	events := make(chan hintResult)
	group.Go(func() { forwardEvents(readCtx, watch, events) })
	// Only the clock of the plugin can tell a silence of silenceBeats heartbeats from a quiet but healthy stream.
	beat := silenceBeats * max(watch.GetHeartbeat(), minHeartbeat)
	silence := u.startSilence(readCtx, &group, beat)
	for {
		select {
		case <-ctx.Done():
			return
		case <-silence.fired:
			return
		case got := <-events:
			if got.err != nil {
				return
			}
			silence.cancel()
			silence = u.startSilence(readCtx, &group, beat)
			u.wakeFor(ctx, got.event)
		}
	}
}

func forwardEvents(ctx context.Context, watch ports.Watch, events chan<- hintResult) {
	for {
		event, err := watch.Receive(ctx)
		select {
		case events <- hintResult{event: event, err: err}:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

type silence struct {
	fired  <-chan struct{}
	cancel context.CancelFunc
}

func (u *WatchChanges) startSilence(ctx context.Context, group *sync.WaitGroup, d time.Duration) silence {
	silenceCtx, cancel := context.WithCancel(ctx)
	fired := make(chan struct{})
	group.Go(func() {
		if u.deps.Clock.Wait(silenceCtx, d) != nil {
			return
		}
		select {
		case fired <- struct{}{}:
		case <-silenceCtx.Done():
		}
	})
	return silence{fired: fired, cancel: cancel}
}

func (u *WatchChanges) wakeFor(ctx context.Context, event ports.HintEvent) {
	if event.IsHeartbeat() {
		return
	}
	vaults, err := u.deps.Host.GetVaults(ctx)
	if err != nil {
		return
	}
	for _, vault := range vaults {
		link, err := u.deps.Links.ReadLink(ctx, vault.ID)
		if err != nil {
			continue
		}
		if link.RemoteVaultID == event.RemoteVaultID && link.ServerSeq < event.Seq {
			u.deps.Waker.Wake(vault.ID)
		}
	}
}
