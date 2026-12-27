package syncvault

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

type waitOutcome int

const (
	waitElapsed waitOutcome = iota
	waitWoken
	waitSignedIn
	waitPassComplete
)

type waitEventResult struct {
	outcome waitOutcome
	result  *passResult
}

// passResult carries the completion of one vault pass goroutine back to the coordinator loop.
type passResult struct {
	vault     domain.Vault
	outcome   ports.PassOutcome
	isSending bool
	round     *allRound
	err       error
}

// allRound tracks the vaults launched by one dispatch over every vault so the loop clears refusal state when all succeed and
// reads the subscription once when a pass reached a connected vault.
type allRound struct {
	remaining   map[domain.VaultID]struct{}
	isFailed    bool
	isRefused   bool
	isConnected bool
}

// pendingVault records a vault woken while its pass was running, whether an account wake forces sending, and any hinted seq.
type pendingVault struct {
	vault       domain.Vault
	isForceSend bool
	isChange    bool
	hintSeq     uint64
}

// activePasses tracks vaults currently running a pass, vaults woken mid-pass, vaults whose last pass failed, vaults whose
// writes were refused and that no later pass has sent or pulled within a pass over every vault, and whether the last
// read of the subscription after a round over every vault failed.
type activePasses struct {
	running      map[domain.VaultID]struct{}
	requeue      map[domain.VaultID]pendingVault
	failed       map[domain.VaultID]struct{}
	refused      map[domain.VaultID]struct{}
	done         chan passResult
	knownVaults  int
	isReadFailed bool
}

func newActivePasses() *activePasses {
	return &activePasses{
		running:      map[domain.VaultID]struct{}{},
		requeue:      map[domain.VaultID]pendingVault{},
		failed:       map[domain.VaultID]struct{}{},
		refused:      map[domain.VaultID]struct{}{},
		done:         make(chan passResult, doneBufferSize),
		knownVaults:  0,
		isReadFailed: false,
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
	case waitElapsed, waitPassComplete:
		return wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}, false
	}
	return wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: false}}, false
}

func waitRetry(ctx context.Context, clock ports.Clock, d time.Duration, done <-chan passResult) (*passResult, error) {
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- clock.Wait(waitCtx, d) }()
	select {
	case err := <-ended:
		return nil, err
	case finished := <-done:
		cancel()
		if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
			return &finished, err
		}
		return &finished, ctx.Err()
	}
}

func waitEvent(ctx context.Context, deps *RunDeps, d time.Duration, isTimed bool, signedIn <-chan struct{}, done <-chan passResult) (waitEventResult, error) {
	if !isTimed {
		return waitForPassOrWake(ctx, deps.Wakes.WatchWakes(), signedIn, done)
	}
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- deps.Clock.Wait(waitCtx, d) }()
	var result waitEventResult
	select {
	case err := <-ended:
		return waitEventResult{outcome: waitElapsed, result: nil}, err
	case finished := <-done:
		result = waitEventResult{outcome: waitPassComplete, result: &finished}
	case <-deps.Wakes.WatchWakes():
		result = waitEventResult{outcome: waitWoken, result: nil}
	case <-signedIn:
		result = waitEventResult{outcome: waitSignedIn, result: nil}
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return result, err
	}
	return result, ctx.Err()
}

func waitForPassOrWake(ctx context.Context, wakes, signedIn <-chan struct{}, done <-chan passResult) (waitEventResult, error) {
	select {
	case <-ctx.Done():
		return waitEventResult{outcome: waitElapsed, result: nil}, ctx.Err()
	case finished := <-done:
		return waitEventResult{outcome: waitPassComplete, result: &finished}, nil
	case <-wakes:
		return waitEventResult{outcome: waitWoken, result: nil}, nil
	case <-signedIn:
		return waitEventResult{outcome: waitSignedIn, result: nil}, nil
	}
}

func pruneRemovedVaults(passes *activePasses, vaults []domain.Vault) {
	if len(passes.failed) == 0 && len(passes.refused) == 0 {
		return
	}
	present := make(map[domain.VaultID]struct{}, len(vaults))
	for _, vault := range vaults {
		present[vault.ID] = struct{}{}
	}
	for id := range passes.failed {
		if _, isPresent := present[id]; !isPresent {
			delete(passes.failed, id)
		}
	}
	for id := range passes.refused {
		if _, isPresent := present[id]; !isPresent {
			delete(passes.refused, id)
		}
	}
}

func addPendingVault(passes *activePasses, vault domain.Vault, pending ports.PendingWakes) {
	prev := passes.requeue[vault.ID]
	passes.requeue[vault.ID] = pendingVault{
		vault:       vault,
		isForceSend: prev.isForceSend,
		isChange:    prev.isChange || slices.Contains(pending.Changed, vault.ID),
		hintSeq:     max(prev.hintSeq, pending.Hinted[vault.ID]),
	}
}

func addWakesOfRunningVault(passes *activePasses, vault domain.Vault, left ports.PendingWakes, isExplicitAll bool) {
	if isExplicitAll {
		passes.requeue[vault.ID] = pendingVault{vault: vault, isForceSend: true, isChange: true, hintSeq: max(passes.requeue[vault.ID].hintSeq, left.Hinted[vault.ID])}
		return
	}
	if left.Hinted[vault.ID] > 0 || slices.Contains(left.Changed, vault.ID) {
		addPendingVault(passes, vault, left)
	}
}

func moveRunningChanges(passes *activePasses, pending ports.PendingWakes) ports.PendingWakes {
	var idle []domain.VaultID
	// A check of the files during a pass writes the same sightings as the pass, and the later write drops what the other found.
	for _, id := range pending.Changed {
		if _, isRunning := passes.running[id]; !isRunning {
			idle = append(idle, id)
			continue
		}
		addPendingVault(passes, domain.Vault{ID: id, Name: "", Path: "", ManagedBy: ""}, pending)
	}
	return ports.PendingWakes{Changed: idle, Hinted: pending.Hinted, IsAll: pending.IsAll}
}

func readSubscription(ctx context.Context, u *RunSync, plan schedule, passes *activePasses, isDue bool) (schedule, bool, error) {
	if !isDue && u.deps.Clock.Now().Before(plan.retryAt) {
		return plan, false, nil
	}
	outcome, err := u.deps.Round.ReadSubscription(ctx, isDue)
	if err != nil {
		return plan, false, err
	}
	if !isDue {
		return extendRetryAfter(u.deps.Clock.Now(), plan, outcome.RetryAfter), false, nil
	}
	passes.isReadFailed = outcome.IsFailed
	if !outcome.IsFailed {
		return plan, false, nil
	}
	plan = u.reschedule(plan, true, outcome.RetryAfter)
	if outcome.Limited != nil {
		wait := u.getDueTime(plan).Sub(u.deps.Clock.Now())
		return plan, true, u.deps.Round.RaiseVaultLimited(ctx, *outcome.Limited, wait)
	}
	return plan, true, nil
}
