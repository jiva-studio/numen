// Package chainloop runs the two couriers of the chain for as long as the plugin runs: a pending chain goes to the server at once,
// and the chain of the server reaches the core at the start, at each sign-in, when another plugin reports a longer one, and
// once an hour besides.
package chainloop

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/shared/netaddr/retry"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/ports"
)

const (
	publishInterval  = time.Second
	longestRetryWait = time.Minute
	adoptInterval    = time.Hour
	publishFailedKey = "chain-publish-failed"
	// publishFailedText names what failed and not that the plugin cannot sync: the vaults sync on their own.
	publishFailedText = "health.chainNotSaved"
)

// Courier is one courier of the chain; it returns whether it changed a chain.
type Courier interface {
	Execute(ctx context.Context) (bool, error)
}

// Stale names the length of a longer chain the server holds, as the core heard it from another plugin; 0 for none.
type Stale interface {
	GetStaleChainLength() uint32
}

// Health keeps the item of a failed publish. Describe logs why the publish failed and returns the key of the sentence about it.
type Health interface {
	ports.Health
	Describe(ctx context.Context, err error) string
}

// Deps are what the loop needs: Publish gives the server the chain the core wants it to hold, and Adopt gives the core the chain
// of the server. Hinted receives when this device has a new identity, which ends the wait of the loop and adopts at once; it
// may be nil.
type Deps struct {
	Publish Courier
	Stale   Stale
	Adopt   Courier
	Clock   ports.Clock
	Jitter  ports.Jitter
	SignIns ports.SignIns
	Health  Health
	Hinted  <-chan struct{}
}

// Loop runs the two couriers of the chain until its context ends.
type Loop struct {
	deps      Deps
	health    publishHealth
	adoptedAt time.Time
	signIns   uint64
	lastStale uint32
}

// publishHealth is what this run knows of the item of a failed publish. The host keeps an item across a restart of the
// plugin, so the unknown state is cleared like a raised one.
type publishHealth uint8

const (
	healthUnknown publishHealth = iota
	healthClear
	healthRaised
)

// NewLoop returns the loop over the dependencies.
func NewLoop(deps Deps) *Loop {
	return &Loop{deps: deps, health: healthUnknown, adoptedAt: time.Time{}, signIns: 0, lastStale: 0}
}

// Execute runs until ctx ends and returns its error with the failures of the last round. A failed round waits from the upper half
// of its doubling backoff up to one minute, or at least the Retry-After of a rate-limited answer; a failed publish is logged and
// shown to the person until a round publishes again. A round that fails with a terminal session error waits for the next sign-in
// that succeeds and resets the backoff. A round on a device without an identity, or before the person chose to use the
// account server, did not reach the server and is no failure. A deleted account is shown as no failed publish: nothing waits to be
// saved in it. An adopt that did not finish, for want of an identity or of
// the choice or for a failure, runs again at the next round; one that
// finished runs again after adoptInterval, at the next sign-in, at the next report of a longer chain or at the next hint.
func (u *Loop) Execute(ctx context.Context) error {
	wait := publishInterval
	for {
		seen := u.deps.SignIns.CountSignIns()
		published, adopted := u.runRound(ctx)
		if err := ctx.Err(); err != nil {
			return errors.Join(err, published, adopted)
		}
		if isTerminal(published) || isTerminal(adopted) {
			if err := waitForSignIn(ctx, u.deps.SignIns.WatchSignIn(u.countOwnSignIn(published, adopted, seen))); err != nil {
				return errors.Join(err, published, adopted)
			}
			wait = publishInterval
			continue
		}
		delay, nextWait, isRateLimited := u.planNextWait(wait, published, adopted)
		if err := u.wait(ctx, delay, isRateLimited); err != nil {
			return errors.Join(err, published, adopted)
		}
		wait = nextWait
	}
}

func (u *Loop) planNextWait(wait time.Duration, published, adopted error) (delay, nextWait time.Duration, isRateLimited bool) {
	if published == nil && adopted == nil {
		return publishInterval, publishInterval, false
	}
	retryAfter := max(getRetryAfter(published), getRetryAfter(adopted))
	return retry.PickPause(wait, retryAfter, u.deps.Jitter.Pick), min(2*wait, longestRetryWait), retryAfter > 0
}

func (u *Loop) countOwnSignIn(published, adopted error, seen uint64) uint64 {
	var own uint64
	if errors.Is(published, session.ErrUnauthenticated) {
		own++
	}
	if errors.Is(adopted, session.ErrUnauthenticated) {
		own++
	}
	return min(seen+own, u.deps.SignIns.CountSignIns())
}

func isTerminal(err error) bool {
	return errors.As(err, new(session.DeviceRevokedError)) || errors.Is(err, session.ErrUpdateRequired) ||
		errors.Is(err, session.ErrUnauthenticated)
}

func waitForSignIn(ctx context.Context, signedIn <-chan struct{}) error {
	select {
	case <-signedIn:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func getRetryAfter(err error) time.Duration {
	limited, _ := errors.AsType[session.RateLimitedError](err)
	return limited.RetryAfter
}

func (u *Loop) runRound(ctx context.Context) (published, adopted error) {
	_, published = u.deps.Publish.Execute(ctx)
	published = ignoreUnsent(published)
	u.reportPublish(ctx, published)
	if stale := u.deps.Stale.GetStaleChainLength(); stale != 0 && stale != u.lastStale {
		u.lastStale, u.adoptedAt = stale, time.Time{}
	}
	if u.deps.SignIns.CountSignIns() != u.signIns || u.deps.Clock.Now().Sub(u.adoptedAt) >= adoptInterval {
		_, adopted = u.deps.Adopt.Execute(ctx)
		if adopted == nil {
			u.adoptedAt, u.signIns = u.deps.Clock.Now(), u.deps.SignIns.CountSignIns()
		}
		adopted = ignoreUnsent(adopted)
	}
	return published, adopted
}

func ignoreUnsent(err error) error {
	if errors.Is(err, session.ErrNoIdentity) || errors.Is(err, session.ErrNotChosen) {
		return nil
	}
	return err
}

func (u *Loop) reportPublish(ctx context.Context, published error) {
	if published == nil || errors.Is(published, session.ErrAccountDeleted) {
		if u.health != healthClear && u.deps.Health.Clear(ctx, publishFailedKey) == nil {
			u.health = healthClear
		}
		return
	}
	item := health.Item{Key: publishFailedKey, Severity: health.Warning, Text: publishFailedText, Detail: u.deps.Health.Describe(ctx, published)}
	if u.deps.Health.Report(ctx, item) == nil {
		u.health = healthRaised
	}
}

func (u *Loop) wait(ctx context.Context, d time.Duration, isRateLimited bool) error {
	if isRateLimited {
		return u.waitRateLimited(ctx, d)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="every path reads ended once, so any buffer lets the waiting goroutine finish"
	ended := make(chan error, 1)
	go func() { ended <- u.deps.Clock.Wait(waitCtx, d) }()
	select {
	case err := <-ended:
		return err
	case <-u.deps.Hinted:
		u.adoptedAt = time.Time{}
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

func (u *Loop) waitRateLimited(ctx context.Context, d time.Duration) error {
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="the loop returns only after it reads ended, so any buffer lets the waiting goroutine finish"
	ended := make(chan error, 1)
	go func() { ended <- u.deps.Clock.Wait(ctx, d) }()
	hinted := u.deps.Hinted
	for {
		select {
		case err := <-ended:
			return err
		case <-hinted:
			u.adoptedAt = time.Time{}
			hinted = nil
		}
	}
}
