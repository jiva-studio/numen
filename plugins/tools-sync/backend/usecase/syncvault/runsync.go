package syncvault

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Round runs one round of the loop: a pass over every connected vault, or over the one vault that changed, whose passes
// send or only pull, and reports whether the round failed. IsRefused and GetRetryAfter tell what the last round found:
// whether the server refused the writes of one of its passes, and the longest wait a server that limits the calls named.
// RaiseLimited warns of its pass the server refused to keep its limits, with wait as the time before the next pass.
type Round interface {
	PassAll(ctx context.Context, isSending bool) (bool, error)
	PassOne(ctx context.Context, id domain.VaultID, isSending bool) (bool, error)
	IsRefused() bool
	GetRetryAfter() time.Duration
	RaiseLimited(ctx context.Context, wait time.Duration) error
}

// Wakes is what the loop is asked to pass over between its rounds.
type Wakes interface {
	WatchWakes() <-chan struct{}
	TakeWakes(isHintTaken bool) ports.PendingWakes
}

// LocalWork reports whether a vault holds a change of this device that is old enough to send, without the server.
type LocalWork interface {
	HasWork(ctx context.Context, id domain.VaultID) (bool, error)
}

// Stream reports whether the stream of hints is open, so the server names each change it holds.
type Stream interface {
	IsStreamOpen() bool
}

// RunDeps are what the loop needs. Interval is read before each wait: it is the time between two passes over every
// vault while the stream of hints is closed. Jitter picks the random part of a wait.
type RunDeps struct {
	Round    Round
	Clock    ports.Clock
	Jitter   ports.Jitter
	Interval func() time.Duration
	Wakes    Wakes
	Work     LocalWork
	Links    ports.Links
	Stream   Stream
	SignIns  ports.SignIns
}

// MaxBackoff is the longest wait after failed passes.
const MaxBackoff = 30 * time.Minute

// SafetyInterval is the mean time between two passes over every vault while the stream of hints is open; each wait is
// picked within a quarter of it either way.
const SafetyInterval = time.Hour

// RunSync passes over every connected vault at start, then over a vault the server names a change of, over a vault whose
// files changed once a change is old enough to send, and over every vault when the server names a change of the account.
// While the stream of hints is open it passes over every vault about once an hour besides, and looks at each interval
// whether the stream closed; while it is closed, it passes at the interval. After a failed pass the wait doubles from the interval up to MaxBackoff, picked at random from its upper half;
// a pass that succeeds, a change of files to send, a sign-in that succeeds or a stream that opens again ends that, and the other hints of the server
// wait for it. A server that limits the
// calls is not called before the wait it named, up to five minutes, a change of files included. While the server refuses
// the writes of the account, the passes only pull, and send again after the same backoff or at once when the server
// names a change of the account, as a subscription bought again.
type RunSync struct {
	deps RunDeps
}

// NewRunSync returns the use case over the dependencies.
func NewRunSync(deps RunDeps) *RunSync {
	return &RunSync{deps: deps}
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

// schedule is when the loop last passed over every vault and how long it waits for the next such pass with the stream
// open, how many passes in a row failed, how many sign-ins had succeeded at the last failure and when it passes after
// them, how many rounds in a row had their writes refused and when the passes send again, and until when a server that
// limits the calls asked for no pass.
type schedule struct {
	lastAll  time.Time
	safety   time.Duration
	next     time.Time
	failures int
	signIns  uint64
	refusals int
	sendAt   time.Time
	retryAt  time.Time
}

// wake is what ended a wait of the loop: the timer of the pass over every vault, or what was named.
type wake struct {
	isTimer bool
	pending ports.PendingWakes
}

func (u *RunSync) runLoop(ctx context.Context) error {
	plan := schedule{lastAll: time.Time{}, safety: 0, next: time.Time{}, failures: 0, signIns: 0, refusals: 0, sendAt: time.Time{}, retryAt: time.Time{}}
	woken := wake{isTimer: true, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}
	for {
		var err error
		if plan, err = u.runRound(ctx, plan, woken); err != nil {
			return err
		}
		if err := u.waitRetryAfter(ctx, plan.retryAt); err != nil {
			return err
		}
		if woken, err = u.wait(ctx, plan); err != nil {
			return err
		}
	}
}

// roundResult is what a round found: whether it failed and whether the server refused the writes of one of its passes.
type roundResult struct {
	isFailed  bool
	isRefused bool
}

func (u *RunSync) runRound(ctx context.Context, plan schedule, woken wake) (schedule, error) {
	isSending := plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt) || woken.pending.IsAll
	isAll := woken.isTimer || woken.pending.IsAll
	plan, result, err := u.passWoken(ctx, plan, woken, isAll, isSending)
	if err != nil {
		return plan, err
	}
	if err := u.deps.Round.RaiseLimited(ctx, u.getDueTime(plan).Sub(u.deps.Clock.Now())); err != nil {
		return plan, err
	}
	return u.countRefusals(plan, result.isRefused, isSending, isAll && !result.isFailed), nil
}

func (u *RunSync) passWoken(ctx context.Context, plan schedule, woken wake, isAll, isSending bool) (schedule, roundResult, error) {
	if !isAll {
		picked, isChangePicked := pickVaults(ctx, &u.deps, woken.pending)
		if isChangePicked && plan.failures > 0 {
			plan = u.reschedule(plan, false)
		}
		result, err := u.passNamed(ctx, picked, isSending)
		if err == nil && result.isFailed {
			plan = u.reschedule(plan, true)
		}
		return plan, result, err
	}
	u.deps.Wakes.TakeWakes(true)
	isFailed, err := u.deps.Round.PassAll(ctx, isSending)
	result := roundResult{isFailed: isFailed, isRefused: u.deps.Round.IsRefused()}
	if err != nil {
		return plan, result, err
	}
	plan = u.reschedule(plan, isFailed)
	if !isFailed {
		plan.lastAll = u.deps.Clock.Now()
	}
	return plan, result, nil
}

func (u *RunSync) passNamed(ctx context.Context, picked []domain.VaultID, isSending bool) (roundResult, error) {
	result := roundResult{isFailed: false, isRefused: false}
	for _, id := range picked {
		isFailed, err := u.deps.Round.PassOne(ctx, id, isSending)
		result.isFailed, result.isRefused = isFailed, result.isRefused || u.deps.Round.IsRefused()
		if err != nil || isFailed {
			return result, err
		}
	}
	return result, nil
}

func pickVaults(ctx context.Context, deps *RunDeps, pending ports.PendingWakes) ([]domain.VaultID, bool) {
	var picked []domain.VaultID
	isPicked := map[domain.VaultID]bool{}
	isChangePicked := false
	for id, seq := range pending.Hinted {
		if link, err := deps.Links.ReadLink(ctx, id); err == nil && link.ServerSeq >= seq {
			continue
		}
		picked, isPicked[id] = append(picked, id), true
	}
	for _, id := range pending.Changed {
		if isPicked[id] {
			isChangePicked = true
			continue
		}
		if hasWork, err := deps.Work.HasWork(ctx, id); err == nil && !hasWork {
			continue
		}
		picked, isPicked[id], isChangePicked = append(picked, id), true, true
	}
	return picked, isChangePicked
}

func (u *RunSync) reschedule(plan schedule, isFailed bool) schedule {
	now := u.deps.Clock.Now()
	if !isFailed {
		plan.failures, plan.safety = 0, SafetyInterval*3/4+u.deps.Jitter.Pick(SafetyInterval/2)
		return plan
	}
	plan.failures++
	plan.signIns = countSignIns(u.deps.SignIns)
	wait := u.getBackoff(plan.failures)
	if retryAfter := u.deps.Round.GetRetryAfter(); retryAfter > 0 {
		wait, plan.retryAt = max(wait, retryAfter), now.Add(retryAfter)
	}
	plan.next = now.Add(wait)
	return plan
}

func (u *RunSync) getDueTime(plan schedule) time.Time {
	if plan.failures > 0 {
		return plan.next
	}
	due := plan.lastAll.Add(u.deps.Interval())
	if u.deps.Stream.IsStreamOpen() {
		due = plan.lastAll.Add(plan.safety)
	}
	if plan.refusals > 0 && plan.sendAt.Before(due) {
		return plan.sendAt
	}
	return due
}

func (u *RunSync) waitRetryAfter(ctx context.Context, retryAt time.Time) error {
	if wait := retryAt.Sub(u.deps.Clock.Now()); wait > 0 {
		return u.deps.Clock.Wait(ctx, wait)
	}
	return nil
}

func (u *RunSync) countRefusals(plan schedule, isRefused, isSending, isWhole bool) schedule {
	switch {
	case isRefused && isSending:
		plan.refusals++
		plan.sendAt = u.deps.Clock.Now().Add(u.getBackoff(plan.refusals))
	case !isRefused && isWhole:
		plan.refusals, plan.sendAt = 0, time.Time{}
	}
	return plan
}

func (u *RunSync) getBackoff(failures int) time.Duration {
	interval := u.deps.Interval()
	limit, ceiling := interval, max(MaxBackoff, interval)
	for range failures {
		if limit >= ceiling {
			break
		}
		limit *= 2
	}
	limit = min(limit, ceiling)
	return limit - limit/2 + u.deps.Jitter.Pick(limit/2)
}

func countSignIns(signIns ports.SignIns) uint64 {
	if signIns == nil {
		return 0
	}
	return signIns.CountSignIns()
}

func watchSignIn(signIns ports.SignIns, isBackingOff bool, seen uint64) <-chan struct{} {
	if !isBackingOff || signIns == nil {
		return nil
	}
	return signIns.WatchSignIn(seen)
}

func isChannelClosed(ch <-chan struct{}) bool {
	select {
	case <-ch:
		return true
	default:
		return false
	}
}

func hasPendingWakes(pending ports.PendingWakes) bool {
	return len(pending.Changed) > 0 || len(pending.Hinted) > 0 || pending.IsAll
}

func newTimerWake() wake {
	return wake{isTimer: true, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}
}

func getWaitStep(deps *RunDeps, plan schedule, due time.Time, signedIn <-chan struct{}) (time.Duration, bool) {
	now := deps.Clock.Now()
	if !now.Before(due) || isChannelClosed(signedIn) {
		return 0, true
	}
	step := due.Sub(now)
	if plan.failures == 0 && deps.Stream.IsStreamOpen() {
		step = min(step, deps.Interval())
	}
	return step, false
}

func takeWaitOutcome(deps *RunDeps, outcome waitOutcome, isBackingOff bool) (wake, bool) {
	switch outcome {
	case waitSignedIn:
		return newTimerWake(), true
	case waitWoken:
		pending := deps.Wakes.TakeWakes(!isBackingOff)
		return wake{isTimer: false, pending: pending}, hasPendingWakes(pending)
	case waitElapsed:
		return wake{}, false
	}
	return wake{}, false
}

type waitOutcome int

const (
	waitElapsed waitOutcome = iota
	waitWoken
	waitSignedIn
)

func (u *RunSync) wait(ctx context.Context, plan schedule) (wake, error) {
	isBackingOff := plan.failures > 0
	signedIn := watchSignIn(u.deps.SignIns, isBackingOff, plan.signIns)
	for {
		if err := ctx.Err(); err != nil {
			return wake{}, err
		}
		step, isDue := getWaitStep(&u.deps, plan, u.getDueTime(plan), signedIn)
		if isDue {
			return newTimerWake(), nil
		}
		outcome, err := waitFor(ctx, &u.deps, step, signedIn)
		if err != nil {
			return wake{}, err
		}
		if woken, isReady := takeWaitOutcome(&u.deps, outcome, isBackingOff); isReady {
			return woken, nil
		}
	}
}

func waitFor(ctx context.Context, deps *RunDeps, d time.Duration, signedIn <-chan struct{}) (waitOutcome, error) {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- deps.Clock.Wait(waitCtx, d) }()
	var outcome waitOutcome
	select {
	case err := <-ended:
		return waitElapsed, err
	case <-deps.Wakes.WatchWakes():
		outcome = waitWoken
	case <-signedIn:
		outcome = waitSignedIn
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return outcome, err
	}
	return outcome, ctx.Err()
}
