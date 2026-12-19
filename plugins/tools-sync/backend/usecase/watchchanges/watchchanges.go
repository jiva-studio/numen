// Package watchchanges keeps the stream of change hints open, wakes the sync of each vault a hint names and tells the
// snapshot of the account what changed.
package watchchanges

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	retryWait        = 3 * time.Second
	longestRetryWait = 2 * time.Minute
	silenceBeats     = 3
	minHeartbeat     = time.Second
)

// ChainStale tells the core that the server holds a longer chain than the core, which wakes Numen Account to adopt it.
type ChainStale interface {
	PutChainStale(ctx context.Context, length uint32) error
}

// Deps are the ports WatchChanges needs.
type Deps struct {
	Hints    ports.Hints
	SignIns  ports.SignIns
	Host     ports.Host
	Links    ports.Links
	Waker    ports.Waker
	Snapshot ports.Snapshot
	Chain    ChainStale
	Clock    ports.Clock
	Jitter   ports.Jitter
}

// WatchChanges reads the stream of hints until its context ends. It keeps the heads of the catalog and of the chain the
// server named. A longer catalog or chain, or a changed subscription, wakes every vault: a vault may be new, renamed or
// given a new key, a device may be revoked, or writes may be allowed again. The heads of a stream that opens after a
// closed stream or a failed open wake every vault once, even while the loop backs off after failed passes, since the
// server may have been away while a pass failed or a change went unnamed.
// The snapshot counts the stream as open only once it sent the heads of the account: a server that sends no hint of the
// account names no change of it, so the passes keep the interval against it.
type WatchChanges struct {
	deps   Deps
	latest ports.AccountHint
	heads  headsState
	drops  chan struct{}
}

// headsState is whether the stream that is open sent the heads of the account, and whether a stream before it did.
type headsState int

const (
	firstHeadsUnread headsState = iota
	headsRead
	laterHeadsUnread
)

// NewWatchChanges returns the use case over deps.
func NewWatchChanges(deps Deps) *WatchChanges {
	var none ports.AccountHint
	return &WatchChanges{deps: deps, latest: none, heads: firstHeadsUnread, drops: make(chan struct{}, 1)}
}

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
		if u.heads == firstHeadsUnread {
			u.heads = laterHeadsUnread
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

func (u *WatchChanges) countOwnSignIn(openErr error, seen uint64) uint64 {
	// The open made the first sign-in after seen itself before the refusal; only a later one brings a session it did not try.
	if errors.Is(openErr, session.ErrUnauthenticated) && u.deps.SignIns.CountSignIns() > seen {
		return seen + 1
	}
	return seen
}

func isTerminal(err error) bool {
	return errors.As(err, new(session.DeviceRevokedError)) || errors.Is(err, session.ErrUpdateRequired) || errors.Is(err, session.ErrNoIdentity) ||
		errors.Is(err, session.ErrSyncNotChosen) || errors.Is(err, session.ErrUnauthenticated) || errors.Is(err, session.ErrAccountDeleted)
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
	select {
	case <-u.drops:
		u.dropHeads()
	default:
	}
	watch, err := u.deps.Hints.Watch(ctx)
	if err != nil {
		return err, nil
	}
	if u.heads != firstHeadsUnread {
		u.heads = laterHeadsUnread
	}
	defer func() {
		u.deps.Snapshot.CloseStream()
		closeErr = watch.Close()
	}()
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
		case <-u.drops:
			u.dropHeads()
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
	switch {
	case event.Account != nil:
		u.applyAccount(ctx, *event.Account)
		return
	case event.Share != nil:
		u.deps.Snapshot.ApplyShare(*event.Share)
		u.deps.Waker.WakeAll()
		return
	case event.IsHeartbeat():
		return
	}
	// A commit of another device changed the stored bytes of the account.
	u.deps.Snapshot.ApplyAccount(ports.AccountHint{CatalogVersion: 0, ChainLength: 0, IsEntitlementChanged: false, IsUsageChanged: true})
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
			u.deps.Waker.WakeForSeq(vault.ID, event.Seq)
		}
	}
}

func (u *WatchChanges) applyAccount(ctx context.Context, hint ports.AccountHint) {
	isReopened := u.heads == laterHeadsUnread
	if u.heads != headsRead {
		u.heads = headsRead
		u.deps.Snapshot.OpenStream()
	}
	u.deps.Snapshot.ApplyAccount(hint)
	isCatalogGrown, isChainGrown := hint.CatalogVersion > u.latest.CatalogVersion, hint.ChainLength > u.latest.ChainLength
	u.latest.CatalogVersion = max(u.latest.CatalogVersion, hint.CatalogVersion)
	// The core returns an error for a report it rejects; the next hint of the account repeats the report.
	if isChainGrown && u.deps.Chain.PutChainStale(ctx, checkedint.ClampUint64ToUint32(hint.ChainLength)) == nil {
		u.latest.ChainLength = hint.ChainLength
	}
	switch {
	case isReopened:
		u.deps.Waker.WakeAllNow()
	case isCatalogGrown || isChainGrown || hint.IsEntitlementChanged:
		u.deps.Waker.WakeAll()
	}
}

// DropAccount closes the stream that is open, for an identity that is gone or belongs to another account. The next stream
// opens with the session of the identity and its heads count as the first ones.
func (u *WatchChanges) DropAccount() {
	select {
	case u.drops <- struct{}{}:
	default:
	}
}

func (u *WatchChanges) dropHeads() {
	var none ports.AccountHint
	u.latest, u.heads = none, firstHeadsUnread
}
