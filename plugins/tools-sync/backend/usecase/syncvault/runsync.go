package syncvault

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Round lists the vaults and runs one pass over a vault at a time, reporting health warnings and rate-limit waits.
type Round interface {
	ListVaults(ctx context.Context) ([]domain.Vault, bool, error)
	PassVault(ctx context.Context, vault domain.Vault, isSending bool) (ports.PassOutcome, error)
	RaiseVaultLimited(ctx context.Context, limited ports.LimitedPass, wait time.Duration) error
	ClearRefused(ctx context.Context) error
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

const doneBufferSize = 16

// RunSync passes over every connected vault concurrently at start, then over a vault the server names a change of, over
// a vault whose files changed once a change is old enough to send, and over every vault when the server names a change
// of the account. Each vault runs on its own pass goroutine so a long pass over one vault does not block another.
// While the stream of hints is open it passes over every vault about once an hour besides, and looks at each interval
// whether the stream closed; while it is closed, it passes at the interval. After a failed pass the wait doubles from
// the interval up to MaxBackoff, picked at random from its upper half; a pass that succeeds, a change of files to send,
// a sign-in that succeeds or a stream that opens again ends that, and the other hints of the server wait for it. A
// server that limits the calls is not called before the wait it named, up to five minutes, a change of files included.
// While the server refuses the writes of the account, the passes only pull, and send again after the same backoff or at
// once when the server names a change of the account, as a subscription bought again.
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

// passDone carries the completion of one vault pass goroutine back to the coordinator loop.
type passDone struct {
	vault     domain.Vault
	outcome   ports.PassOutcome
	isSending bool
	isAll     bool
	err       error
}

// allRound tracks the vaults launched for one pass-all round so the loop clears refusal state when all succeed.
type allRound struct {
	remaining map[domain.VaultID]struct{}
	isFailed  bool
	isRefused bool
}

// activePasses tracks vaults currently running a pass and vaults woken while their pass was running.
type activePasses struct {
	running     map[domain.VaultID]struct{}
	requeue     map[domain.VaultID]domain.Vault
	done        chan passDone
	knownVaults int
	all         *allRound
}

func newActivePasses() *activePasses {
	return &activePasses{
		running:     map[domain.VaultID]struct{}{},
		requeue:     map[domain.VaultID]domain.Vault{},
		done:        make(chan passDone, doneBufferSize),
		knownVaults: 0,
		all:         nil,
	}
}

func (p *activePasses) drain() {
	for len(p.running) > 0 {
		d := <-p.done
		delete(p.running, d.vault.ID)
	}
}

func (p *activePasses) hasIdleVault() bool {
	return len(p.running) == 0 || len(p.running) < p.knownVaults
}

func (u *RunSync) runLoop(ctx context.Context) error {
	loopCtx, cancel := context.WithCancel(ctx)
	passes := newActivePasses()
	defer func() {
		cancel()
		passes.drain()
	}()
	plan := schedule{lastAll: time.Time{}, safety: 0, next: time.Time{}, failures: 0, signIns: 0, refusals: 0, sendAt: time.Time{}, retryAt: time.Time{}}
	var err error
	if plan, err = u.dispatch(loopCtx, plan, passes, newTimerWake()); err != nil {
		return err
	}
	for {
		if plan, err = u.stepLoop(loopCtx, plan, passes); err != nil {
			return err
		}
	}
}

func (u *RunSync) stepLoop(ctx context.Context, plan schedule, passes *activePasses) (schedule, error) {
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	var err error
	if plan, err = u.drainReady(ctx, plan, passes); err != nil {
		return plan, err
	}
	if wait := plan.retryAt.Sub(u.deps.Clock.Now()); wait > 0 {
		return u.waitRetryAfter(ctx, plan, passes, wait)
	}
	u.dispatchRequeued(ctx, plan, passes)
	return u.waitAndDispatch(ctx, plan, passes)
}

func (u *RunSync) drainReady(ctx context.Context, plan schedule, passes *activePasses) (schedule, error) {
	for {
		select {
		case d := <-passes.done:
			var err error
			if plan, err = u.finishPass(ctx, plan, passes, d); err != nil {
				return plan, err
			}
		default:
			return plan, nil
		}
	}
}

func (u *RunSync) waitRetryAfter(ctx context.Context, plan schedule, passes *activePasses, wait time.Duration) (schedule, error) {
	d, isDone, err := waitRetry(ctx, u.deps.Clock, wait, passes.done)
	if err != nil {
		return plan, err
	}
	if isDone {
		return u.finishPass(ctx, plan, passes, d)
	}
	return plan, nil
}

func (u *RunSync) dispatchRequeued(ctx context.Context, plan schedule, passes *activePasses) {
	if len(passes.requeue) == 0 {
		return
	}
	isSending := u.isSending(plan, false)
	for id, vault := range passes.requeue {
		if _, isRunning := passes.running[id]; isRunning {
			continue
		}
		delete(passes.requeue, id)
		u.startVault(ctx, passes, vault, isSending, false)
	}
}

func (u *RunSync) waitAndDispatch(ctx context.Context, plan schedule, passes *activePasses) (schedule, error) {
	isBackingOff := plan.failures > 0
	signedIn := watchSignIn(u.deps.SignIns, isBackingOff, plan.signIns)
	step, isDue := getWaitStep(&u.deps, plan, u.getDueTime(plan), signedIn)
	if isDue && passes.hasIdleVault() {
		return u.dispatch(ctx, plan, passes, newTimerWake())
	}
	ev, err := waitEvent(ctx, &u.deps, step, passes.hasIdleVault(), signedIn, passes.done)
	if err != nil {
		return plan, err
	}
	return u.applyEvent(ctx, plan, passes, ev, isBackingOff)
}

func (u *RunSync) applyEvent(ctx context.Context, plan schedule, passes *activePasses, ev waitEventResult, isBackingOff bool) (schedule, error) {
	if ev.outcome == waitPassDone {
		return u.finishPass(ctx, plan, passes, ev.done)
	}
	woken, isReady := takeWaitOutcome(&u.deps, ev.outcome, isBackingOff)
	if !isReady {
		return plan, nil
	}
	return u.dispatch(ctx, plan, passes, woken)
}

func (u *RunSync) isSending(plan schedule, isAllWake bool) bool {
	return plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt) || isAllWake
}

func (u *RunSync) dispatch(ctx context.Context, plan schedule, passes *activePasses, woken wake) (schedule, error) {
	isSending := u.isSending(plan, woken.pending.IsAll)
	if woken.isTimer || woken.pending.IsAll {
		return u.dispatchAll(ctx, plan, passes, isSending, woken.pending.IsAll)
	}
	return u.dispatchNamed(ctx, plan, passes, woken.pending, isSending), nil
}

func (u *RunSync) dispatchAll(ctx context.Context, plan schedule, passes *activePasses, isSending, isExplicitAll bool) (schedule, error) {
	u.deps.Wakes.TakeWakes(true)
	vaults, isFailed, err := u.deps.Round.ListVaults(ctx)
	if err != nil {
		return plan, err
	}
	if isFailed {
		return u.reschedule(plan, true, 0), nil
	}
	passes.knownVaults = len(vaults)
	plan = u.markAllStarted(plan)
	if len(vaults) == 0 {
		return u.finishAllSuccess(ctx, plan, false)
	}
	round := &allRound{remaining: map[domain.VaultID]struct{}{}, isFailed: false, isRefused: false}
	for _, vault := range vaults {
		if _, isRunning := passes.running[vault.ID]; isRunning {
			if isExplicitAll {
				passes.requeue[vault.ID] = vault
			}
			continue
		}
		round.remaining[vault.ID] = struct{}{}
		u.startVault(ctx, passes, vault, isSending, true)
	}
	if len(round.remaining) > 0 {
		passes.all = round
	}
	return plan, nil
}

func (u *RunSync) markAllStarted(plan schedule) schedule {
	plan.lastAll = u.deps.Clock.Now()
	if plan.safety == 0 {
		plan.safety = SafetyInterval*3/4 + u.deps.Jitter.Pick(SafetyInterval/2)
	}
	return plan
}

func (u *RunSync) dispatchNamed(ctx context.Context, plan schedule, passes *activePasses, pending ports.PendingWakes, isSending bool) schedule {
	picked, isChangePicked := pickVaults(ctx, &u.deps, pending)
	if isChangePicked && plan.failures > 0 {
		plan = u.reschedule(plan, false, 0)
	}
	for _, id := range picked {
		vault := domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}
		if _, isRunning := passes.running[id]; isRunning {
			passes.requeue[id] = vault
			continue
		}
		u.startVault(ctx, passes, vault, isSending, false)
	}
	return plan
}

func (u *RunSync) startVault(ctx context.Context, passes *activePasses, vault domain.Vault, isSending, isAll bool) {
	passes.running[vault.ID] = struct{}{}
	go func() {
		outcome, err := u.deps.Round.PassVault(ctx, vault, isSending)
		passes.done <- passDone{vault: vault, outcome: outcome, isSending: isSending, isAll: isAll, err: err}
	}()
}

func (u *RunSync) finishPass(ctx context.Context, plan schedule, passes *activePasses, d passDone) (schedule, error) {
	delete(passes.running, d.vault.ID)
	if d.err != nil {
		return plan, d.err
	}
	var err error
	if plan, err = u.applyPassOutcome(ctx, plan, d); err != nil {
		return plan, err
	}
	if plan, err = u.updateAllRound(ctx, plan, passes, d); err != nil {
		return plan, err
	}
	u.relaunchIfRequeued(ctx, plan, passes, d.vault.ID)
	return plan, nil
}

func (u *RunSync) applyPassOutcome(ctx context.Context, plan schedule, d passDone) (schedule, error) {
	if d.outcome.IsFailed {
		plan = u.reschedule(plan, true, d.outcome.RetryAfter)
		if d.outcome.Limited != nil {
			wait := u.getDueTime(plan).Sub(u.deps.Clock.Now())
			if err := u.deps.Round.RaiseVaultLimited(ctx, *d.outcome.Limited, wait); err != nil {
				return plan, err
			}
		}
	} else if plan.failures > 0 {
		plan = u.reschedule(plan, false, 0)
	}
	if d.outcome.IsRefused && d.isSending && (plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt)) {
		plan = u.countRefusals(plan, true, true, false)
	}
	return plan, nil
}

func (u *RunSync) updateAllRound(ctx context.Context, plan schedule, passes *activePasses, d passDone) (schedule, error) {
	if !d.isAll || passes.all == nil {
		return plan, nil
	}
	if _, isMember := passes.all.remaining[d.vault.ID]; !isMember {
		return plan, nil
	}
	delete(passes.all.remaining, d.vault.ID)
	passes.all.isFailed = passes.all.isFailed || d.outcome.IsFailed
	passes.all.isRefused = passes.all.isRefused || d.outcome.IsRefused
	if len(passes.all.remaining) > 0 {
		return plan, nil
	}
	completed := passes.all
	passes.all = nil
	if completed.isFailed {
		return plan, nil
	}
	return u.finishAllSuccess(ctx, plan, completed.isRefused)
}

func (u *RunSync) finishAllSuccess(ctx context.Context, plan schedule, isRefused bool) (schedule, error) {
	plan = u.reschedule(plan, false, 0)
	plan.lastAll = u.deps.Clock.Now()
	if isRefused {
		return plan, nil
	}
	plan = u.countRefusals(plan, false, false, true)
	return plan, u.deps.Round.ClearRefused(ctx)
}

func (u *RunSync) relaunchIfRequeued(ctx context.Context, plan schedule, passes *activePasses, id domain.VaultID) {
	vault, isRequeued := passes.requeue[id]
	if !isRequeued || u.deps.Clock.Now().Before(plan.retryAt) {
		return
	}
	delete(passes.requeue, id)
	u.startVault(ctx, passes, vault, u.isSending(plan, false), false)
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

func (u *RunSync) reschedule(plan schedule, isFailed bool, retryAfter time.Duration) schedule {
	now := u.deps.Clock.Now()
	if !isFailed {
		plan.failures, plan.safety = 0, SafetyInterval*3/4+u.deps.Jitter.Pick(SafetyInterval/2)
		return plan
	}
	plan.failures++
	plan.signIns = countSignIns(u.deps.SignIns)
	wait := u.getBackoff(plan.failures)
	if retryAfter > 0 {
		wait = max(wait, retryAfter)
		if retryAt := now.Add(retryAfter); retryAt.After(plan.retryAt) {
			plan.retryAt = retryAt
		}
	}
	if next := now.Add(wait); next.After(plan.next) {
		plan.next = next
	}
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
	case waitElapsed, waitPassDone:
		return wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}, false
	}
	return wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}, false
}

type waitOutcome int

const (
	waitElapsed waitOutcome = iota
	waitWoken
	waitSignedIn
	waitPassDone
)

type waitEventResult struct {
	outcome waitOutcome
	done    passDone
}

func waitRetry(ctx context.Context, clock ports.Clock, d time.Duration, done <-chan passDone) (passDone, bool, error) {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- clock.Wait(waitCtx, d) }()
	select {
	case err := <-ended:
		return passDone{}, false, err
	case finished := <-done:
		cancel()
		if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
			return finished, true, err
		}
		return finished, true, ctx.Err()
	}
}

func waitEvent(ctx context.Context, deps *RunDeps, d time.Duration, isTimed bool, signedIn <-chan struct{}, done <-chan passDone) (waitEventResult, error) {
	if !isTimed {
		return waitUntimed(ctx, deps.Wakes.WatchWakes(), signedIn, done)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- deps.Clock.Wait(waitCtx, d) }()
	var result waitEventResult
	select {
	case err := <-ended:
		return waitEventResult{outcome: waitElapsed, done: passDone{}}, err
	case finished := <-done:
		result = waitEventResult{outcome: waitPassDone, done: finished}
	case <-deps.Wakes.WatchWakes():
		result = waitEventResult{outcome: waitWoken, done: passDone{}}
	case <-signedIn:
		result = waitEventResult{outcome: waitSignedIn, done: passDone{}}
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return result, err
	}
	return result, ctx.Err()
}

func waitUntimed(ctx context.Context, wakes, signedIn <-chan struct{}, done <-chan passDone) (waitEventResult, error) {
	select {
	case <-ctx.Done():
		return waitEventResult{outcome: waitElapsed, done: passDone{}}, ctx.Err()
	case finished := <-done:
		return waitEventResult{outcome: waitPassDone, done: finished}, nil
	case <-wakes:
		return waitEventResult{outcome: waitWoken, done: passDone{}}, nil
	case <-signedIn:
		return waitEventResult{outcome: waitSignedIn, done: passDone{}}, nil
	}
}
