package syncvault

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/round"
)

// Warner tells what the subscription means for the changes.
type Warner interface {
	Execute(ctx context.Context) error
}

// Pass is one pass over one vault. Execute pulls and sends, Pull only pulls. Both return subscription.ErrWritesRefused
// when changes of the vault stay unsent because the server refuses the writes of the account.
type Pass interface {
	Execute(ctx context.Context, id domain.VaultID) error
	Pull(ctx context.Context, id domain.VaultID) error
}

// RunDeps are what the loop needs. Interval is read before each wait. Changed names a vault whose files changed, and
// Hinted a vault the server has changes of. Jitter picks the random part of a wait after a failed pass.
type RunDeps struct {
	Pass     Pass
	Host     ports.Host
	State    ports.Links
	Health   ports.Health
	Clock    ports.Clock
	Jitter   ports.Jitter
	Warn     Warner
	Interval func() time.Duration
	Changed  <-chan domain.VaultID
	Hinted   <-chan domain.VaultID
	Describe func(err error) string
	Report   func(ctx context.Context, vault domain.VaultID, err error)
}

// MaxBackoff is the longest wait after failed passes.
const MaxBackoff = 30 * time.Minute

// RunSync passes over every connected vault at an interval, and at once over a vault whose files changed or that the
// server has changes of. After a failed pass the wait doubles from the interval up to MaxBackoff, picked at random
// from its upper half; a pass that succeeds or a change of files ends that, and a hint of the server waits for it.
// A server that limits the calls is not called before the wait it named, up to five minutes, a change of files included.
// While the server refuses the writes of the account, the loop keeps the interval, and the passes send again after the
// same backoff and only pull before it.
type RunSync struct {
	clock    ports.Clock
	jitter   ports.Jitter
	interval func() time.Duration
	changed  <-chan domain.VaultID
	hinted   <-chan domain.VaultID
	round    *round.Round
}

// NewRunSync returns the use case over the dependencies.
func NewRunSync(deps RunDeps) *RunSync {
	return &RunSync{
		clock: deps.Clock, jitter: deps.Jitter, interval: deps.Interval, changed: deps.Changed, hinted: deps.Hinted,
		round: round.NewRound(round.Deps{
			Pass: deps.Pass, Host: deps.Host, Links: deps.State, Health: deps.Health, Warn: deps.Warn, Describe: deps.Describe, Report: deps.Report,
		}),
	}
}

// Execute runs until ctx ends and returns its error. A server that is away raises a warning and the loop waits longer
// after each failed pass.
func (u *RunSync) Execute(ctx context.Context) error {
	err := u.runLoop(ctx)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// schedule is when the loop passes over every vault next, how many passes in a row failed, how many rounds in a row
// had their writes refused and when the passes send again, and until when a server that limits the calls asked for no pass.
type schedule struct {
	next     time.Time
	failures int
	refusals int
	sendAt   time.Time
	retryAt  time.Time
}

func (u *RunSync) runLoop(ctx context.Context) error {
	plan := schedule{next: time.Time{}, failures: 0, refusals: 0, sendAt: time.Time{}, retryAt: time.Time{}}
	id, kind := domain.VaultID(""), wakeTimer
	for {
		var err error
		if plan, err = u.runRound(ctx, plan, id, kind); err != nil {
			return err
		}
		if err := u.waitRetryAfter(ctx, plan.retryAt); err != nil {
			return err
		}
		if id, kind, err = u.wait(ctx, plan.next, plan.failures > 0); err != nil {
			return err
		}
	}
}

func (u *RunSync) runRound(ctx context.Context, plan schedule, id domain.VaultID, kind wakeKind) (schedule, error) {
	isSending := plan.refusals == 0 || !u.clock.Now().Before(plan.sendAt)
	u.round.Begin(isSending)
	var isFailed bool
	var err error
	if kind == wakeTimer {
		isFailed, err = u.round.PassAll(ctx)
	} else {
		if kind == wakeChange && plan.failures > 0 {
			plan = u.reschedule(plan, false)
		}
		isFailed, err = u.round.PassOne(ctx, id)
	}
	if err != nil {
		return plan, err
	}
	if kind == wakeTimer || isFailed {
		plan = u.reschedule(plan, isFailed)
	}
	if err := u.round.RaiseLimited(ctx, plan.next.Sub(u.clock.Now())); err != nil {
		return plan, err
	}
	return u.countRefusals(plan, isSending, kind == wakeTimer && !isFailed), nil
}

func (u *RunSync) reschedule(plan schedule, isFailed bool) schedule {
	now := u.clock.Now()
	if !isFailed {
		plan.next, plan.failures = now.Add(u.interval()), 0
		return plan
	}
	plan.failures++
	wait := u.getBackoff(plan.failures)
	if retryAfter := u.round.GetRetryAfter(); retryAfter > 0 {
		wait, plan.retryAt = max(wait, retryAfter), now.Add(retryAfter)
	}
	plan.next = now.Add(wait)
	return plan
}

func (u *RunSync) waitRetryAfter(ctx context.Context, retryAt time.Time) error {
	if wait := retryAt.Sub(u.clock.Now()); wait > 0 {
		return u.clock.Wait(ctx, wait)
	}
	return nil
}

func (u *RunSync) countRefusals(plan schedule, isSending, isWhole bool) schedule {
	isRefused := u.round.IsRefused()
	switch {
	case isRefused && isSending:
		plan.refusals++
		plan.sendAt = u.clock.Now().Add(u.getBackoff(plan.refusals))
	case !isRefused && isWhole:
		plan.refusals, plan.sendAt = 0, time.Time{}
	}
	return plan
}

func (u *RunSync) getBackoff(failures int) time.Duration {
	interval := u.interval()
	limit, ceiling := interval, max(MaxBackoff, interval)
	for range failures {
		if limit >= ceiling {
			break
		}
		limit *= 2
	}
	limit = min(limit, ceiling)
	return limit - limit/2 + u.jitter.Pick(limit/2)
}

// wakeKind is what ended a wait of the loop.
type wakeKind int

const (
	wakeTimer wakeKind = iota + 1
	wakeChange
	wakeHint
)

func (u *RunSync) wait(ctx context.Context, next time.Time, isBackingOff bool) (domain.VaultID, wakeKind, error) {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- u.clock.Wait(waitCtx, max(0, next.Sub(u.clock.Now()))) }()
	hints := u.hinted
	if isBackingOff {
		hints = nil
	}
	var id domain.VaultID
	kind := wakeChange
	select {
	case err := <-ended:
		return "", wakeTimer, err
	case id = <-u.changed:
	case id = <-hints:
		kind = wakeHint
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return "", kind, err
	}
	return id, kind, ctx.Err()
}
