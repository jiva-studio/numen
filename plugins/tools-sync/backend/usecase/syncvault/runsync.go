package syncvault

import (
	"context"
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

// passResult carries the completion of one vault pass goroutine back to the coordinator loop.
type passResult struct {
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

// activePasses tracks vaults currently running a pass, vaults woken mid-pass, and vaults whose last pass failed.
type activePasses struct {
	running     map[domain.VaultID]struct{}
	requeue     map[domain.VaultID]domain.Vault
	failed      map[domain.VaultID]struct{}
	done        chan passResult
	knownVaults int
	all         *allRound
}

func newActivePasses() *activePasses {
	return &activePasses{
		running:     map[domain.VaultID]struct{}{},
		requeue:     map[domain.VaultID]domain.Vault{},
		failed:      map[domain.VaultID]struct{}{},
		done:        make(chan passResult, doneBufferSize),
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
	if plan, err = dispatchWake(loopCtx, u, plan, passes, newTimerWake()); err != nil {
		return err
	}
	for {
		if plan, err = stepLoop(loopCtx, u, plan, passes); err != nil {
			return err
		}
	}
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

func stepLoop(ctx context.Context, u *RunSync, plan schedule, passes *activePasses) (schedule, error) {
	if err := ctx.Err(); err != nil {
		return plan, err
	}
	var err error
	if plan, err = drainReadyPasses(ctx, u, plan, passes); err != nil {
		return plan, err
	}
	if wait := plan.retryAt.Sub(u.deps.Clock.Now()); wait > 0 {
		return waitRetryAfter(ctx, u, plan, passes, wait)
	}
	dispatchRequeuedVaults(ctx, u, plan, passes)
	return waitAndDispatch(ctx, u, plan, passes)
}

func drainReadyPasses(ctx context.Context, u *RunSync, plan schedule, passes *activePasses) (schedule, error) {
	for {
		select {
		case d := <-passes.done:
			var err error
			if plan, err = finishVaultPass(ctx, u, plan, passes, d); err != nil {
				return plan, err
			}
		default:
			return plan, nil
		}
	}
}

func waitRetryAfter(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, wait time.Duration) (schedule, error) {
	d, err := waitRetry(ctx, u.deps.Clock, wait, passes.done)
	if d != nil {
		delete(passes.running, d.vault.ID)
	}
	if err != nil {
		return plan, err
	}
	if d != nil {
		return finishVaultPass(ctx, u, plan, passes, *d)
	}
	return plan, nil
}

func dispatchRequeuedVaults(ctx context.Context, u *RunSync, plan schedule, passes *activePasses) {
	if len(passes.requeue) == 0 {
		return
	}
	isSending := isSendingAllowed(u, plan, false)
	for id, vault := range passes.requeue {
		if _, isRunning := passes.running[id]; isRunning {
			continue
		}
		delete(passes.requeue, id)
		startVaultPass(ctx, u, passes, vault, isSending, false)
	}
}

func waitAndDispatch(ctx context.Context, u *RunSync, plan schedule, passes *activePasses) (schedule, error) {
	isBackingOff := plan.failures > 0
	signedIn := watchSignIn(u.deps.SignIns, isBackingOff, plan.signIns)
	step, isDue := getWaitStep(&u.deps, plan, u.getDueTime(plan), signedIn)
	if isDue && passes.hasIdleVault() {
		return dispatchWake(ctx, u, plan, passes, newTimerWake())
	}
	ev, err := waitEvent(ctx, &u.deps, step, passes.hasIdleVault(), signedIn, passes.done)
	if ev.result != nil {
		delete(passes.running, ev.result.vault.ID)
	}
	if err != nil {
		return plan, err
	}
	return applyWaitEvent(ctx, u, plan, passes, ev, isBackingOff)
}

func applyWaitEvent(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, ev waitEventResult, isBackingOff bool) (schedule, error) {
	if ev.outcome == waitPassComplete && ev.result != nil {
		return finishVaultPass(ctx, u, plan, passes, *ev.result)
	}
	woken, isReady := takeWaitOutcome(&u.deps, ev.outcome, isBackingOff)
	if !isReady {
		return plan, nil
	}
	return dispatchWake(ctx, u, plan, passes, woken)
}

func isSendingAllowed(u *RunSync, plan schedule, isAllWake bool) bool {
	return plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt) || isAllWake
}

func dispatchWake(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, woken wake) (schedule, error) {
	isSending := isSendingAllowed(u, plan, woken.pending.IsAll)
	if woken.isTimer || woken.pending.IsAll {
		return dispatchAllVaults(ctx, u, plan, passes, isSending, woken.pending.IsAll)
	}
	return dispatchNamedVaults(ctx, u, plan, passes, woken.pending, isSending), nil
}

func dispatchAllVaults(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, isSending, isExplicitAll bool) (schedule, error) {
	u.deps.Wakes.TakeWakes(true)
	vaults, isFailed, err := u.deps.Round.ListVaults(ctx)
	if err != nil {
		return plan, err
	}
	if isFailed {
		return u.reschedule(plan, true, 0), nil
	}
	pruneRemovedFailed(passes, vaults)
	passes.knownVaults = len(vaults)
	plan = markAllStarted(u, plan)
	if len(vaults) == 0 {
		return finishAllSuccess(ctx, u, plan, false)
	}
	round := passes.all
	if round == nil {
		round = &allRound{remaining: map[domain.VaultID]struct{}{}, isFailed: false, isRefused: false}
	}
	for _, vault := range vaults {
		if _, isRunning := passes.running[vault.ID]; isRunning {
			if isExplicitAll {
				passes.requeue[vault.ID] = vault
			}
			continue
		}
		round.remaining[vault.ID] = struct{}{}
		startVaultPass(ctx, u, passes, vault, isSending, true)
	}
	if len(round.remaining) > 0 {
		passes.all = round
	}
	return plan, nil
}

func markAllStarted(u *RunSync, plan schedule) schedule {
	now := u.deps.Clock.Now()
	plan.lastAll = now
	if plan.safety == 0 {
		plan.safety = SafetyInterval*3/4 + u.deps.Jitter.Pick(SafetyInterval/2)
	}
	if plan.failures > 0 {
		plan.signIns = countSignIns(u.deps.SignIns)
		if !now.Before(plan.next) {
			plan.next = now.Add(u.deps.Interval())
		}
	}
	if plan.refusals > 0 && !now.Before(plan.sendAt) {
		plan.sendAt = now.Add(u.deps.Interval())
	}
	return plan
}

func dispatchNamedVaults(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, pending ports.PendingWakes, isSending bool) schedule {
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
		startVaultPass(ctx, u, passes, vault, isSending, false)
	}
	return plan
}

func startVaultPass(ctx context.Context, u *RunSync, passes *activePasses, vault domain.Vault, isSending, isAll bool) {
	passes.running[vault.ID] = struct{}{}
	go func() {
		outcome, err := u.deps.Round.PassVault(ctx, vault, isSending)
		passes.done <- passResult{vault: vault, outcome: outcome, isSending: isSending, isAll: isAll, err: err}
	}()
}

func finishVaultPass(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, d passResult) (schedule, error) {
	delete(passes.running, d.vault.ID)
	if d.err != nil {
		return plan, d.err
	}
	var err error
	if plan, err = applyPassOutcome(ctx, u, plan, passes, d); err != nil {
		return plan, err
	}
	if plan, err = updateAllRound(ctx, u, plan, passes, d); err != nil {
		return plan, err
	}
	startRequeuedVault(ctx, u, plan, passes, d.vault.ID)
	return plan, nil
}

func applyPassOutcome(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, d passResult) (schedule, error) {
	plan = applyFailureOutcome(u, plan, passes, d)
	if d.outcome.IsFailed && d.outcome.Limited != nil {
		wait := u.getDueTime(plan).Sub(u.deps.Clock.Now())
		if err := u.deps.Round.RaiseVaultLimited(ctx, *d.outcome.Limited, wait); err != nil {
			return plan, err
		}
	}
	if shouldCountRefusal(u, plan, passes, d) {
		plan = u.countRefusals(plan, true, true, false)
	}
	return plan, nil
}

func shouldCountRefusal(u *RunSync, plan schedule, passes *activePasses, d passResult) bool {
	if !d.outcome.IsRefused || !d.isSending {
		return false
	}
	if d.isAll && passes.all != nil {
		return !passes.all.isRefused
	}
	return plan.refusals == 0 || !u.deps.Clock.Now().Before(plan.sendAt)
}

func applyFailureOutcome(u *RunSync, plan schedule, passes *activePasses, d passResult) schedule {
	if d.outcome.IsFailed {
		passes.failed[d.vault.ID] = struct{}{}
		return u.reschedule(plan, true, d.outcome.RetryAfter)
	}
	delete(passes.failed, d.vault.ID)
	if plan.failures > 0 && len(passes.failed) == 0 {
		return u.reschedule(plan, false, 0)
	}
	return plan
}

func updateAllRound(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, d passResult) (schedule, error) {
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
	return finishAllSuccess(ctx, u, plan, completed.isRefused)
}

func finishAllSuccess(ctx context.Context, u *RunSync, plan schedule, isRefused bool) (schedule, error) {
	plan = u.reschedule(plan, false, 0)
	plan.lastAll = u.deps.Clock.Now()
	if isRefused {
		return plan, nil
	}
	plan = u.countRefusals(plan, false, false, true)
	return plan, u.deps.Round.ClearRefused(ctx)
}

func startRequeuedVault(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, id domain.VaultID) {
	vault, isRequeued := passes.requeue[id]
	if !isRequeued || u.deps.Clock.Now().Before(plan.retryAt) {
		return
	}
	delete(passes.requeue, id)
	startVaultPass(ctx, u, passes, vault, isSendingAllowed(u, plan, false), false)
}
