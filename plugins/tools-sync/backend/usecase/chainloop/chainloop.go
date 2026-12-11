// Package chainloop runs the two couriers of the chain for as long as the plugin runs: a pending chain goes to the server at once,
// and the chain of the server reaches the core when the server names a longer one, and once an hour besides.
package chainloop

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	publishInterval  = time.Second
	longestRetryWait = time.Minute
	adoptInterval    = time.Hour
	publishFailedKey = "chain-publish-failed"
	// publishFailedText names what failed and not that the plugin cannot sync: the vaults sync on their own.
	publishFailedText = "Could not save the change of the devices on the server"
	maxDetail         = 500
)

// Courier is one courier of the chain; it returns whether it changed a chain.
type Courier interface {
	Execute(ctx context.Context) (bool, error)
}

// Deps are what the loop needs: Publish gives the server the chain the core wants it to hold, and Adopt gives the core the chain
// of the server. Hinted receives when the server names a longer chain, which ends the wait of the loop and adopts it at
// once; it may be nil.
type Deps struct {
	Publish Courier
	Adopt   Courier
	Clock   ports.Clock
	Jitter  ports.Jitter
	SignIns ports.SignIns
	Health  ports.Health
	Hinted  <-chan struct{}
}

// Loop runs the two couriers of the chain until its context ends.
type Loop struct {
	deps       Deps
	isFailed   bool
	isClean    bool
	isAdoptDue bool
	adoptedAt  time.Time
}

// NewLoop returns the loop over the dependencies.
func NewLoop(deps Deps) *Loop {
	return &Loop{deps: deps, isFailed: false, isClean: false, isAdoptDue: true, adoptedAt: time.Time{}}
}

// Execute runs until ctx ends and returns its error with the failures of the last round. A failed round waits from the upper half
// of its doubling backoff up to one minute, or at least the Retry-After of a rate-limited answer; a failed publish is logged and
// shown to the person until a round publishes again. A round that fails with a terminal session error waits for the next sign-in
// that succeeds and resets the backoff. A round on a device that did not choose Numen Sync did not reach the server and is no
// failure. An adopt that did not finish, for want of the choice or for a failure, runs again at the next round; one that finished
// runs again after adoptInterval or at the next hint.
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
	return max(u.pickWait(wait), retryAfter), min(2*wait, longestRetryWait), retryAfter > 0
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

func (u *Loop) pickWait(d time.Duration) time.Duration {
	return d/2 + u.deps.Jitter.Pick(d-d/2)
}

func getRetryAfter(err error) time.Duration {
	limited, _ := errors.AsType[session.RateLimitedError](err)
	return limited.RetryAfter
}

func (u *Loop) runRound(ctx context.Context) (published, adopted error) {
	_, published = u.deps.Publish.Execute(ctx)
	published = ignoreNotChosen(published)
	u.reportPublish(ctx, published)
	if u.isAdoptDue || u.deps.Clock.Now().Sub(u.adoptedAt) >= adoptInterval {
		_, adopted = u.deps.Adopt.Execute(ctx)
		if u.isAdoptDue = adopted != nil; !u.isAdoptDue {
			u.adoptedAt = u.deps.Clock.Now()
		}
		adopted = ignoreNotChosen(adopted)
	}
	return published, adopted
}

func ignoreNotChosen(err error) error {
	if errors.Is(err, session.ErrSyncNotChosen) {
		return nil
	}
	return err
}

func (u *Loop) reportPublish(ctx context.Context, published error) {
	if published == nil {
		// The host keeps an item across a restart of the plugin, so the first good round clears it whether or not this run raised it.
		if (u.isFailed || !u.isClean) && u.deps.Health.Clear(ctx, publishFailedKey) == nil {
			u.isFailed, u.isClean = false, true
		}
		return
	}
	item := health.Item{Key: publishFailedKey, Severity: health.Warning, Text: publishFailedText, Detail: truncate(published.Error(), maxDetail)}
	if u.deps.Health.Report(ctx, item) == nil {
		u.isFailed = true
	}
}

func truncate(text string, limit int) string {
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit])
	}
	return text
}

func (u *Loop) wait(ctx context.Context, d time.Duration, isRateLimited bool) error {
	if isRateLimited {
		return u.waitRateLimited(ctx, d)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- u.deps.Clock.Wait(waitCtx, d) }()
	select {
	case err := <-ended:
		return err
	case <-u.deps.Hinted:
		u.isAdoptDue = true
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return ctx.Err()
}

func (u *Loop) waitRateLimited(ctx context.Context, d time.Duration) error {
	ended := make(chan error, 1)
	go func() { ended <- u.deps.Clock.Wait(ctx, d) }()
	hinted := u.deps.Hinted
	for {
		select {
		case err := <-ended:
			return err
		case <-hinted:
			u.isAdoptDue = true
			hinted = nil
		}
	}
}
