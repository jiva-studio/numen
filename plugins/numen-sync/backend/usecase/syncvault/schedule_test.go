package syncvault

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
)

func newScheduleFixture() *runFixture {
	f := newRunFixture()
	f.jitter.PickFn = func(limit time.Duration) time.Duration { return limit }
	return f
}

func takePass(t *testing.T, passes *activePasses) passResult {
	t.Helper()
	select {
	case d := <-passes.done:
		return d
	case <-t.Context().Done():
		t.Fatal("no pass ended")
		return passResult{}
	}
}

func TestMarkAllStarted_PicksTheSafetyWaitOnceWithinAQuarterOfAnHourEitherWay(t *testing.T) {
	f := newScheduleFixture()

	plan := markAllStarted(f.uc, schedule{})
	if plan.safety != 75*time.Minute || !plan.lastAll.Equal(f.clock.Now()) {
		t.Fatalf("markAllStarted() = %+v, want the safety wait of 75m from now", plan)
	}
	if again := markAllStarted(f.uc, schedule{safety: 50 * time.Minute}); again.safety != 50*time.Minute {
		t.Errorf("markAllStarted() over a safety wait of 50m = %v, want it kept", again.safety)
	}
}

func TestMarkAllStarted_MovesTheWaitsOfFailedAndRefusedPassesOnlyWhenTheyAreDue(t *testing.T) {
	f := newScheduleFixture()
	f.signIns.addSignIn()
	now := f.clock.Now()
	past, future := now.Add(-time.Second), now.Add(time.Hour)

	for _, one := range []struct {
		name string
		plan schedule
		want schedule
	}{
		{name: "nothing failed", plan: schedule{next: past, sendAt: past}, want: schedule{next: past, sendAt: past}},
		{name: "a failure due", plan: schedule{failures: 1, next: past}, want: schedule{failures: 1, signIns: 1, next: now.Add(time.Minute)}},
		{name: "a failure not due", plan: schedule{failures: 1, next: future}, want: schedule{failures: 1, signIns: 1, next: future}},
		{name: "a refusal due", plan: schedule{refusals: 1, sendAt: past}, want: schedule{refusals: 1, sendAt: now.Add(time.Minute)}},
		{name: "a refusal not due", plan: schedule{refusals: 1, sendAt: future}, want: schedule{refusals: 1, sendAt: future}},
	} {
		one.plan.safety, one.want.safety, one.want.lastAll = time.Hour, time.Hour, now
		if got := markAllStarted(f.uc, one.plan); got != one.want {
			t.Errorf("%s: markAllStarted() = %+v, want %+v", one.name, got, one.want)
		}
	}
}

func TestReschedule_KeepsTheSignInsOfAFailureAndTheRetryAfterOfTheServer(t *testing.T) {
	f := newScheduleFixture()
	f.signIns.addSignIn()
	f.signIns.addSignIn()
	now := f.clock.Now()

	plan := f.uc.reschedule(schedule{}, true, 0)
	if plan.signIns != 2 || !plan.retryAt.IsZero() {
		t.Errorf("reschedule() of a failure = %+v, want the two sign-ins and no retry-after", plan)
	}
	if plan := f.uc.reschedule(schedule{}, true, time.Nanosecond); !plan.retryAt.Equal(now.Add(time.Nanosecond)) {
		t.Errorf("reschedule() with a retry-after of 1ns = %+v, want it kept", plan)
	}
}

func TestGetDueTime_ReturnsTheSendTimeOfRefusedWritesOnlyBeforeThePassOverEveryVault(t *testing.T) {
	f := newScheduleFixture()
	lastAll := f.clock.Now()

	if due := f.uc.getDueTime(schedule{lastAll: lastAll, refusals: 1, sendAt: lastAll.Add(time.Hour)}); !due.Equal(lastAll.Add(time.Minute)) {
		t.Errorf("getDueTime() with the send after the interval = %v, want the interval", due.Sub(lastAll))
	}
	if due := f.uc.getDueTime(schedule{lastAll: lastAll, refusals: 1, sendAt: lastAll.Add(time.Second)}); !due.Equal(lastAll.Add(time.Second)) {
		t.Errorf("getDueTime() with the send before the interval = %v, want the send", due.Sub(lastAll))
	}
}

func TestCountRefused_CountsARefusedSendAndClearsOnlyOnAWholeRoundNotRefused(t *testing.T) {
	f := newScheduleFixture()
	before := schedule{refusals: 2, sendAt: f.clock.Now().Add(time.Hour)}

	for _, one := range []struct {
		isRefused, isSending, isWhole bool
		want                          schedule
	}{
		{isRefused: true, isSending: false, isWhole: false, want: before},
		{isRefused: false, isSending: true, isWhole: false, want: before},
		{isRefused: false, isSending: false, isWhole: false, want: before},
		{isRefused: true, isSending: false, isWhole: true, want: before},
		{isRefused: true, isSending: true, isWhole: false, want: schedule{refusals: 3, sendAt: f.clock.Now().Add(8 * time.Minute)}},
		{isRefused: false, isSending: false, isWhole: true, want: schedule{}},
	} {
		if got := f.uc.countRefusals(before, one.isRefused, one.isSending, one.isWhole); got != one.want {
			t.Errorf("countRefusals(refused %v, sending %v, whole %v) = %+v, want %+v", one.isRefused, one.isSending, one.isWhole, got, one.want)
		}
	}
}

func TestGetBackoff_StaysAtTheLongestAfterManyFailures(t *testing.T) {
	f := newScheduleFixture()

	if got := f.uc.getBackoff(200); got != MaxBackoff {
		t.Errorf("getBackoff(200) = %v, want %v", got, MaxBackoff)
	}
}

func TestIsSendingAllowed_SendsWhileNothingIsRefused(t *testing.T) {
	f := newScheduleFixture()

	if !isSendingAllowed(f.uc, schedule{sendAt: f.clock.Now().Add(time.Hour)}, false) {
		t.Error("isSendingAllowed() with no refusal = false, want true")
	}
}

func TestExecute_ReturnsTheErrorOfAFailedPassAndStopsThePassesStillRunning(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("blocked", 1)
	f.addVault("failing", 1)
	refused := errors.New("the host refuses the warning")
	f.health.ReportErr = refused
	f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
		if id == "failing" {
			return errors.New("disk full")
		}
		<-ctx.Done()
		return ctx.Err()
	}

	if err := f.uc.Execute(t.Context()); !errors.Is(err, refused) {
		t.Errorf("Execute() = %v, want %v", err, refused)
	}
}

// cancelingHealth cancels the loop when it is asked to raise a warning, and refuses it.
type cancelingHealth struct {
	round.Health
	cancel context.CancelFunc
	err    error
}

func (h cancelingHealth) Report(context.Context, health.Item) error {
	h.cancel()
	return h.err
}

func TestExecute_ReturnsTheCancelOfItsContextOverTheErrorTheLoopEndedWith(t *testing.T) {
	f := newScheduleFixture()
	f.host.Err = errors.New("host down")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	f.uc.deps.Round = newRoundOver(f, cancelingHealth{Health: f.health, cancel: cancel, err: errors.New("the host refuses the warning")})

	if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() = %v, want context.Canceled", err)
	}
}

func TestStepLoop_ReturnsTheErrorOfAPassThatEndedBeforeIt(t *testing.T) {
	f := newScheduleFixture()
	f.clock.WaitFn = func(context.Context, time.Duration) error { return nil }
	passes := newActivePasses()
	failed := errors.New("the host refuses the warning")
	passes.done <- passResult{vault: domain.Vault{ID: "v1"}, err: failed}

	if _, err := stepLoop(t.Context(), f.uc, schedule{retryAt: f.clock.Now().Add(time.Minute)}, passes); !errors.Is(err, failed) {
		t.Errorf("stepLoop() = %v, want %v", err, failed)
	}
}

func TestStepLoop_StartsTheVaultsWokenWhileTheirPassRan(t *testing.T) {
	f := newScheduleFixture()
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	passes := newActivePasses()
	passes.requeue["v1"] = pendingVault{vault: domain.Vault{ID: "v1"}, isChange: true}

	if _, err := stepLoop(t.Context(), f.uc, schedule{lastAll: f.clock.Now().Add(-time.Hour)}, passes); err != nil {
		t.Fatal(err)
	}
	if calls := f.pass.GetCalls(); !slices.Equal(calls, []domain.VaultID{"v1"}) {
		t.Errorf("passes over %v, want v1", calls)
	}
}

func TestWaitRetryAfter_FinishesAPassThatEndsDuringTheWait(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}
	passes.done <- passResult{vault: domain.Vault{ID: "v1"}, outcome: ports.PassOutcome{IsFailed: true}}

	plan, err := waitRetryAfter(t.Context(), f.uc, schedule{}, passes, time.Minute)
	if err != nil || plan.failures != 1 {
		t.Errorf("waitRetryAfter() = (%+v, %v), want the failure counted", plan, err)
	}
	if len(passes.running) != 0 {
		t.Errorf("running = %v, want none", passes.running)
	}
}

func TestWaitRetryAfter_ReturnsThePlanWhenTheWaitEndsOrFails(t *testing.T) {
	f := newScheduleFixture()
	plan := schedule{failures: 2}
	f.clock.WaitFn = func(context.Context, time.Duration) error { return nil }

	if got, err := waitRetryAfter(t.Context(), f.uc, plan, newActivePasses(), time.Minute); got != plan || err != nil {
		t.Errorf("waitRetryAfter() that elapsed = (%+v, %v), want the plan", got, err)
	}
	stopped := errors.New("the clock stopped")
	f.clock.WaitFn = func(context.Context, time.Duration) error { return stopped }
	if got, err := waitRetryAfter(t.Context(), f.uc, plan, newActivePasses(), time.Minute); got != plan || !errors.Is(err, stopped) {
		t.Errorf("waitRetryAfter() that failed = (%+v, %v), want the plan and %v", got, err, stopped)
	}
	f.clock.WaitFn = func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return stopped
	}
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}
	passes.done <- passResult{vault: domain.Vault{ID: "v1"}}
	got, err := waitRetryAfter(t.Context(), f.uc, plan, passes, time.Minute)
	if got != plan || !errors.Is(err, stopped) || len(passes.running) != 0 {
		t.Errorf("waitRetryAfter() of a pass that ended as the clock failed = (%+v, %v) with %v running, want the plan, %v and the pass forgotten", got, err, passes.running, stopped)
	}
}

func TestDispatchRequeuedVaults_StartsEveryWokenVaultNotRunning(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	passes.running["busy"] = struct{}{}
	passes.requeue["busy"] = pendingVault{vault: domain.Vault{ID: "busy"}, isChange: true}
	for n := range 20 {
		id := domain.VaultID(fmt.Sprintf("idle-%02d", n))
		passes.requeue[id] = pendingVault{vault: domain.Vault{ID: id}, isChange: true}
	}

	dispatchRequeuedVaults(t.Context(), f.uc, schedule{}, passes)

	if len(passes.running) != 21 || len(passes.requeue) != 1 {
		t.Errorf("running %d and waiting %d, want the 20 idle vaults started and busy waiting", len(passes.running), len(passes.requeue))
	}
	for range 20 {
		takePass(t, passes)
	}
}

func TestWaitAndDispatch_FinishesARunningPassBeforeItPassesOverEveryVault(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("v1", 1)
	passes := newActivePasses()
	passes.running["v1"], passes.knownVaults = struct{}{}, 1
	passes.done <- passResult{vault: domain.Vault{ID: "v1"}, outcome: ports.PassOutcome{IsFailed: true}}

	plan, err := waitAndDispatch(t.Context(), f.uc, schedule{}, passes)
	if err != nil || plan.failures != 1 {
		t.Fatalf("waitAndDispatch() = (%+v, %v), want the failed pass finished", plan, err)
	}
	if len(passes.running) != 0 || f.host.Calls != 0 {
		t.Errorf("running %v after %d listings, want the pass finished and no listing", passes.running, f.host.Calls)
	}
}

func TestWaitAndDispatch_ForgetsAPassThatEndedWithTheErrorOfTheClock(t *testing.T) {
	f := newScheduleFixture()
	stopped := errors.New("the clock stopped")
	f.clock.WaitFn = func(ctx context.Context, _ time.Duration) error {
		<-ctx.Done()
		return stopped
	}
	passes := newActivePasses()
	passes.running["v1"], passes.knownVaults = struct{}{}, 2
	passes.done <- passResult{vault: domain.Vault{ID: "v1"}}
	plan := schedule{lastAll: f.clock.Now(), safety: time.Hour}

	got, err := waitAndDispatch(t.Context(), f.uc, plan, passes)
	if got != plan || !errors.Is(err, stopped) {
		t.Errorf("waitAndDispatch() = (%+v, %v), want the plan and %v", got, err, stopped)
	}
	if len(passes.running) != 0 {
		t.Errorf("running = %v, want the ended pass forgotten", passes.running)
	}
}

func TestDispatchAllVaults_ClearsThePendingWakesAndPassesOverNoVault(t *testing.T) {
	f := newScheduleFixture()
	f.wakes.Wake("v1")
	passes := newActivePasses()
	passes.failed["gone"] = struct{}{}

	plan, err := dispatchAllVaults(t.Context(), f.uc, schedule{failures: 1}, passes, true, false)
	if err != nil || plan.failures != 0 {
		t.Fatalf("dispatchAllVaults() = (%+v, %v), want a round over no vault that succeeded", plan, err)
	}
	if pending := f.wakes.TakeWakes(true); hasPendingWakes(pending) {
		t.Errorf("wakes left = %+v, want them taken", pending)
	}
	if len(passes.failed) != 0 {
		t.Errorf("failed = %v, want the removed vault forgotten", passes.failed)
	}
	if !slices.Contains(f.health.Cleared, subscriptiondomain.RefusedKey) {
		t.Errorf("cleared = %v, want the refused warning cleared", f.health.Cleared)
	}
}

func TestDispatchAllVaults_BacksOffOrReturnsTheErrorOfAFailedListing(t *testing.T) {
	f := newScheduleFixture()
	f.host.Err = errors.New("host down")

	plan, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, newActivePasses(), true, false)
	if err != nil || plan.failures != 1 {
		t.Errorf("dispatchAllVaults() = (%+v, %v), want a failure counted", plan, err)
	}
	refused := errors.New("the host refuses the warning")
	f.health.ReportErr = refused
	if _, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, newActivePasses(), true, false); !errors.Is(err, refused) {
		t.Errorf("dispatchAllVaults() = %v, want %v", err, refused)
	}
}

func TestDispatchAllVaults_WakesARunningVaultToSendAfterItsPassWhenTheServerNamesTheAccount(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("v1", 1)
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}
	passes.requeue["v1"] = pendingVault{vault: domain.Vault{ID: "v1"}, hintSeq: 4}

	if _, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, passes, true, true); err != nil {
		t.Fatal(err)
	}
	if got := passes.requeue["v1"]; !got.isForceSend || !got.isChange || got.hintSeq != 4 || got.vault.ID != "v1" {
		t.Errorf("waiting = %+v, want v1 to send after its pass with the seq 4 kept", got)
	}
	if calls := f.countPasses(); calls != 0 {
		t.Errorf("%d passes, want none over the running vault", calls)
	}
}

func TestDispatchNamedVaults_EndsTheBackoffOnlyOnAChangeAfterAFailure(t *testing.T) {
	f := newScheduleFixture()
	f.work.vaults["v1"] = true
	changed := ports.PendingWakes{Changed: []domain.VaultID{"v1"}, Hinted: nil}

	for _, one := range []struct {
		failures, want int
		safety         time.Duration
	}{
		{failures: 1, want: 0, safety: 75 * time.Minute},
		{failures: 0, want: 0, safety: time.Hour},
	} {
		passes := newActivePasses()
		plan := dispatchNamedVaults(t.Context(), f.uc, schedule{failures: one.failures, safety: time.Hour}, passes, changed, true)
		if plan.failures != one.want || plan.safety != one.safety {
			t.Errorf("dispatchNamedVaults() after %d failures = %+v, want %d failures and the safety wait %v", one.failures, plan, one.want, one.safety)
		}
		takePass(t, passes)
	}
}

func TestDispatchNamedVaults_StartsTheVaultsNamedAfterARunningOne(t *testing.T) {
	f := newScheduleFixture()
	f.work.vaults["busy"], f.work.vaults["idle"] = true, true
	passes := newActivePasses()
	passes.running["busy"] = struct{}{}

	dispatchNamedVaults(t.Context(), f.uc, schedule{}, passes, ports.PendingWakes{Changed: []domain.VaultID{"busy", "idle"}, Hinted: nil}, true)

	if _, isStarted := passes.running["idle"]; !isStarted {
		t.Fatalf("running = %v, want idle started", passes.running)
	}
	if d := takePass(t, passes); d.vault.ID != "idle" {
		t.Errorf("pass over %s, want idle", d.vault.ID)
	}
	if !passes.requeue["busy"].isChange {
		t.Errorf("waiting = %+v, want busy to pass again after its pass", passes.requeue)
	}
}

func TestFinishVaultPass_ReturnsTheErrorsOfThePassAndOfWhatFollowsIt(t *testing.T) {
	f := newScheduleFixture()
	failed := errors.New("the host refuses the warning")

	if _, err := finishVaultPass(t.Context(), f.uc, schedule{}, newActivePasses(), passResult{vault: domain.Vault{ID: "v1"}, err: failed}); !errors.Is(err, failed) {
		t.Errorf("finishVaultPass() of a failed pass = %v, want %v", err, failed)
	}

	f.health.ReportErr = failed
	limited := ports.PassOutcome{IsFailed: true, RetryAfter: time.Minute, Limited: &ports.LimitedPass{Vault: domain.Vault{ID: "v1"}, Err: errors.New("too many calls")}}
	if _, err := finishVaultPass(t.Context(), f.uc, schedule{}, newActivePasses(), passResult{vault: domain.Vault{ID: "v1"}, outcome: limited}); !errors.Is(err, failed) {
		t.Errorf("finishVaultPass() of a limited pass = %v, want %v", err, failed)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	round := &allRound{remaining: map[domain.VaultID]struct{}{"v1": {}}}
	connected := passResult{vault: domain.Vault{ID: "v1"}, outcome: ports.PassOutcome{IsConnected: true}, round: round}
	if _, err := finishVaultPass(ctx, f.uc, schedule{}, newActivePasses(), connected); !errors.Is(err, context.Canceled) {
		t.Errorf("finishVaultPass() of a round whose subscription read failed = %v, want context.Canceled", err)
	}
}

func TestFinishVaultPass_StartsTheVaultAgainWhenItWasWokenDuringThePass(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}
	passes.requeue["v1"] = pendingVault{vault: domain.Vault{ID: "v1"}, isChange: true}

	if _, err := finishVaultPass(t.Context(), f.uc, schedule{}, passes, passResult{vault: domain.Vault{ID: "v1"}}); err != nil {
		t.Fatal(err)
	}
	if _, isStarted := passes.running["v1"]; !isStarted {
		t.Fatalf("running = %v, want v1 started again", passes.running)
	}
	if d := takePass(t, passes); d.vault.ID != "v1" {
		t.Errorf("pass over %s, want v1 again", d.vault.ID)
	}
}

func TestApplyPassOutcome_CountsTheRefusedWritesOfALimitedPass(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	outcome := ports.PassOutcome{
		IsFailed: true, IsRefused: true, RetryAfter: time.Minute,
		Limited: &ports.LimitedPass{Vault: domain.Vault{ID: "v1"}, Err: errors.New("too many calls")},
	}

	plan, err := applyPassOutcome(t.Context(), f.uc, schedule{}, passes, passResult{vault: domain.Vault{ID: "v1"}, outcome: outcome, isSending: true})
	if err != nil || plan.refusals != 1 {
		t.Errorf("applyPassOutcome() = (%+v, %v), want the refusal counted", plan, err)
	}
	if _, isRefused := passes.refused["v1"]; !isRefused {
		t.Errorf("refused = %v, want v1", passes.refused)
	}
}

func TestTrackRefusedVault_KeepsAVaultRefusedUntilAPassThatSendsOrBelongsToARoundSucceeds(t *testing.T) {
	round := &allRound{remaining: map[domain.VaultID]struct{}{}}
	for _, one := range []struct {
		name                         string
		isRefused, isFailed, sending bool
		round                        *allRound
		want                         bool
	}{
		{name: "refused while pulling", isRefused: true, want: false},
		{name: "refused while sending", isRefused: true, sending: true, want: true},
		{name: "sent", sending: true, want: false},
		{name: "pulled in a round", round: round, want: false},
		{name: "pulled alone", want: true},
		{name: "failed while sending", isFailed: true, sending: true, want: true},
		{name: "refused while pulling in a round", isRefused: true, round: round, want: true},
	} {
		passes := newActivePasses()
		if one.name != "refused while pulling" {
			passes.refused["v1"] = struct{}{}
		}
		trackRefusedVault(passes, passResult{
			vault: domain.Vault{ID: "v1"}, outcome: ports.PassOutcome{IsRefused: one.isRefused, IsFailed: one.isFailed}, isSending: one.sending, round: one.round,
		})
		if _, got := passes.refused["v1"]; got != one.want {
			t.Errorf("%s: refused = %v, want %v", one.name, got, one.want)
		}
	}
}

func TestShouldCountRefused_CountsARefusedSendOncePerRoundAndOncePerBackoff(t *testing.T) {
	f := newScheduleFixture()
	now := f.clock.Now()
	refused := ports.PassOutcome{IsRefused: true}
	for _, one := range []struct {
		name string
		plan schedule
		d    passResult
		want bool
	}{
		{name: "pulled", d: passResult{outcome: refused}, want: false},
		{name: "first of a round", d: passResult{outcome: refused, isSending: true, round: &allRound{}}, want: true},
		{name: "later in a round", d: passResult{outcome: refused, isSending: true, round: &allRound{isRefused: true}}, want: false},
		{name: "alone with no refusal", d: passResult{outcome: refused, isSending: true}, want: true},
		{name: "alone during the backoff", plan: schedule{refusals: 1, sendAt: now.Add(time.Minute)}, d: passResult{outcome: refused, isSending: true}, want: false},
		{name: "alone after the backoff", plan: schedule{refusals: 1, sendAt: now}, d: passResult{outcome: refused, isSending: true}, want: true},
	} {
		if got := shouldCountRefusal(f.uc, one.plan, one.d); got != one.want {
			t.Errorf("%s: shouldCountRefusal() = %v, want %v", one.name, got, one.want)
		}
	}
}

func TestApplyFailureOutcome_BacksOffAFailedPassAndEndsTheBackoffWhenNothingFails(t *testing.T) {
	f := newScheduleFixture()
	plan := schedule{lastAll: f.clock.Now(), safety: time.Hour}

	failed := applyFailureOutcome(f.uc, plan, newActivePasses(), passResult{vault: domain.Vault{ID: "v1"}, outcome: ports.PassOutcome{IsFailed: true}})
	if failed.failures != 1 {
		t.Errorf("applyFailureOutcome() of a failed pass = %+v, want a failure", failed)
	}
	for _, one := range []struct {
		failures int
		want     schedule
	}{
		{failures: 1, want: schedule{lastAll: plan.lastAll, safety: 75 * time.Minute}},
		{failures: 0, want: plan},
	} {
		plan.failures = one.failures
		if got := applyFailureOutcome(f.uc, plan, newActivePasses(), passResult{vault: domain.Vault{ID: "v1"}}); got != one.want {
			t.Errorf("applyFailureOutcome() after %d failures = %+v, want %+v", one.failures, got, one.want)
		}
	}
}

func TestExtendRetryAfter_MovesTheWaitsOnlyForARetryAfter(t *testing.T) {
	now := time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)

	if got := extendRetryAfter(now, schedule{}, 0); got != (schedule{}) {
		t.Errorf("extendRetryAfter(0) = %+v, want the plan", got)
	}
	want := schedule{next: now.Add(time.Nanosecond), retryAt: now.Add(time.Nanosecond)}
	if got := extendRetryAfter(now, schedule{}, time.Nanosecond); got != want {
		t.Errorf("extendRetryAfter(1ns) = %+v, want %+v", got, want)
	}
}

func TestUpdateAllRound_EndsARoundOnlyWithItsLastVaultAndRemembersWhatItsVaultsFound(t *testing.T) {
	for _, one := range []struct {
		name      string
		round     allRound
		outcome   ports.PassOutcome
		wantEnded bool
		wantClear bool
		wantReads int
	}{
		{name: "a vault not of the round", round: allRound{}, wantEnded: false},
		{name: "after a failed vault", round: allRound{remaining: map[domain.VaultID]struct{}{"v1": {}}, isFailed: true}, wantEnded: false},
		{name: "after a refused vault", round: allRound{remaining: map[domain.VaultID]struct{}{"v1": {}}, isRefused: true}, wantEnded: true},
		{name: "with a refused vault", round: allRound{remaining: map[domain.VaultID]struct{}{"v1": {}}}, outcome: ports.PassOutcome{IsRefused: true}, wantEnded: true},
		{name: "after a connected vault", round: allRound{remaining: map[domain.VaultID]struct{}{"v1": {}}, isConnected: true}, wantEnded: true, wantClear: true, wantReads: 1},
	} {
		f := newScheduleFixture()
		round := one.round
		before := schedule{lastAll: f.clock.Now().Add(-time.Hour), safety: time.Hour}

		plan, err := updateAllRound(t.Context(), f.uc, before, newActivePasses(), passResult{vault: domain.Vault{ID: "v1"}, outcome: one.outcome, round: &round})
		if err != nil {
			t.Fatal(err)
		}
		if isEnded := plan.lastAll.Equal(f.clock.Now()); isEnded != one.wantEnded {
			t.Errorf("%s: round ended %v, want %v", one.name, isEnded, one.wantEnded)
		}
		if isCleared := slices.Contains(f.health.Cleared, subscriptiondomain.RefusedKey); isCleared != one.wantClear {
			t.Errorf("%s: refused warning cleared %v, want %v", one.name, isCleared, one.wantClear)
		}
		if f.warn.Calls != one.wantReads {
			t.Errorf("%s: %d subscription reads, want %d", one.name, f.warn.Calls, one.wantReads)
		}
	}
}

func TestFinishAllSuccess_EndsTheBackoffUnlessAVaultStillFailsAndClearsTheRefusedWrites(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	passes.isReadFailed = true

	plan, err := finishAllSuccess(t.Context(), f.uc, schedule{failures: 1, refusals: 2}, passes, false)
	if err != nil || plan.failures != 0 || plan.refusals != 0 || !plan.lastAll.Equal(f.clock.Now()) || passes.isReadFailed {
		t.Errorf("finishAllSuccess() = (%+v, %v) with the read failed %v, want the backoff and the refusals ended", plan, err, passes.isReadFailed)
	}
	passes.failed["v2"] = struct{}{}
	if plan, err := finishAllSuccess(t.Context(), f.uc, schedule{failures: 1}, passes, false); err != nil || plan.failures != 1 {
		t.Errorf("finishAllSuccess() with a vault failing = (%+v, %v), want the backoff kept", plan, err)
	}
}

func TestFinishAllSuccess_KeepsTheRefusedWritesOfARefusedRoundAndReturnsTheErrorOfClearingThem(t *testing.T) {
	f := newScheduleFixture()

	if plan, err := finishAllSuccess(t.Context(), f.uc, schedule{refusals: 2}, newActivePasses(), true); err != nil || plan.refusals != 2 || len(f.health.Cleared) != 0 {
		t.Errorf("finishAllSuccess() of a refused round = (%+v, %v) clearing %v, want the refusals kept", plan, err, f.health.Cleared)
	}
	failed := errors.New("the host refuses")
	f.health.ClearErrs[subscriptiondomain.RefusedKey] = failed
	if _, err := finishAllSuccess(t.Context(), f.uc, schedule{}, newActivePasses(), false); !errors.Is(err, failed) {
		t.Errorf("finishAllSuccess() = %v, want %v", err, failed)
	}
}

func TestStartRequeuedVault_StartsAWokenVaultOnlyWhenItsWaitIsOver(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("v1", 5)
	now := f.clock.Now()
	later := now.Add(time.Hour)
	for _, one := range []struct {
		name  string
		entry pendingVault
		plan  schedule
		want  bool
	}{
		{name: "during a retry-after", entry: pendingVault{isChange: true}, plan: schedule{retryAt: later}, want: false},
		{name: "a hint during a backoff", entry: pendingVault{hintSeq: 9}, plan: schedule{failures: 1, next: later}, want: false},
		{name: "a change during a backoff", entry: pendingVault{isChange: true}, plan: schedule{failures: 1, next: later}, want: true},
		{name: "a forced send during a backoff", entry: pendingVault{isForceSend: true}, plan: schedule{failures: 1, next: later}, want: true},
		{name: "a hint with no failure", entry: pendingVault{hintSeq: 9}, plan: schedule{next: later}, want: true},
		{name: "a hint at the seq of the vault", entry: pendingVault{hintSeq: 5}, want: false},
		{name: "a change at the seq of the vault", entry: pendingVault{isChange: true, hintSeq: 5}, want: true},
		{name: "a hint past the seq of the vault", entry: pendingVault{hintSeq: 6}, want: true},
		{name: "a hint of seq 1 at the seq of the vault", entry: pendingVault{hintSeq: 1}, want: false},
		{name: "no hint", entry: pendingVault{}, want: true},
	} {
		passes := newActivePasses()
		one.entry.vault = domain.Vault{ID: "v1"}
		passes.requeue["v1"] = one.entry

		startRequeuedVault(t.Context(), f.uc, one.plan, passes, "v1")

		_, isStarted := passes.running["v1"]
		if isStarted != one.want {
			t.Errorf("%s: started %v, want %v", one.name, isStarted, one.want)
		}
		if _, isWaiting := passes.requeue["v1"]; isStarted && isWaiting {
			t.Errorf("%s: v1 started and still waiting", one.name)
		}
		if isStarted {
			takePass(t, passes)
		}
	}
}

func TestStartRequeuedVault_SendsWhenForcedOrAllowed(t *testing.T) {
	f := newScheduleFixture()
	refusing := schedule{refusals: 1, sendAt: f.clock.Now().Add(time.Hour)}
	for _, one := range []struct {
		name  string
		entry pendingVault
		plan  schedule
		want  bool
	}{
		{name: "forced during a refusal", entry: pendingVault{isForceSend: true}, plan: refusing, want: true},
		{name: "woken during a refusal", entry: pendingVault{isChange: true}, plan: refusing, want: false},
		{name: "woken with no refusal", entry: pendingVault{isChange: true}, want: true},
	} {
		passes := newActivePasses()
		one.entry.vault = domain.Vault{ID: "v1"}
		passes.requeue["v1"] = one.entry

		startRequeuedVault(t.Context(), f.uc, one.plan, passes, "v1")

		if d := takePass(t, passes); d.isSending != one.want {
			t.Errorf("%s: sending %v, want %v", one.name, d.isSending, one.want)
		}
	}
}

func newRoundOver(f *runFixture, h round.Health) *round.Round {
	return round.NewRound(round.Deps{
		Pass: f.pass, Host: f.host, Links: f.links, Health: h, Warn: f.warn,
		Describe: func(err error) (string, map[string]string) { return "desc:" + err.Error(), nil },
		Report:   func(context.Context, domain.VaultID, error) {},
	})
}

func TestDispatchAllVaults_PassesAgainOverARunningVaultNamedBeforeTheRoundOfTheTimer(t *testing.T) {
	for _, one := range []struct {
		name string
		wake func(*fakeWakes)
		want pendingVault
	}{
		{name: "its files changed", wake: func(w *fakeWakes) { w.Wake("v1") }, want: pendingVault{vault: domain.Vault{ID: "v1", Name: "v1"}, isChange: true}},
		{name: "the server named a change", wake: func(w *fakeWakes) { w.WakeForSeq("v1", 7) }, want: pendingVault{vault: domain.Vault{ID: "v1", Name: "v1"}, hintSeq: 7}},
	} {
		f := newScheduleFixture()
		f.addVault("v1", 1)
		passes := newActivePasses()
		passes.running["v1"] = struct{}{}
		one.wake(f.wakes)

		if _, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, passes, true, false); err != nil {
			t.Fatal(err)
		}
		if got := passes.requeue["v1"]; got != one.want {
			t.Errorf("%s: waiting = %+v, want %+v", one.name, got, one.want)
		}
	}
}

func TestDispatchAllVaults_RequeuesNoRunningVaultWithoutAWake(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("v1", 1)
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}

	if _, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, passes, true, false); err != nil {
		t.Fatal(err)
	}
	if len(passes.requeue) != 0 {
		t.Errorf("waiting = %+v, want no second pass", passes.requeue)
	}
}

func TestDispatchAllVaults_SendsAgainWhenTheServerNamedTheAccountBeforeTheRoundOfTheTimer(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("busy", 1)
	f.addVault("idle", 1)
	passes := newActivePasses()
	passes.running["busy"] = struct{}{}
	f.wakes.pending.IsAll = true

	if _, err := dispatchAllVaults(t.Context(), f.uc, schedule{}, passes, false, false); err != nil {
		t.Fatal(err)
	}
	if !passes.requeue["busy"].isForceSend {
		t.Errorf("waiting = %+v, want busy to send after its pass", passes.requeue)
	}
	if d := takePass(t, passes); d.vault.ID != "idle" || !d.isSending {
		t.Errorf("pass over %s sending %v, want idle sending", d.vault.ID, d.isSending)
	}
}

func TestDispatchNamedVaults_ReadsTheFilesOfARunningVaultInAPassAfterIt(t *testing.T) {
	f := newScheduleFixture()
	passes := newActivePasses()
	passes.running["v1"] = struct{}{}

	dispatchNamedVaults(t.Context(), f.uc, schedule{}, passes, ports.PendingWakes{Changed: []domain.VaultID{"v1"}, Hinted: nil}, true)

	if f.work.calls != 0 {
		t.Errorf("the files were read %d times beside the pass, want none", f.work.calls)
	}
	if !passes.requeue["v1"].isChange {
		t.Errorf("waiting = %+v, want v1 to pass again after its pass", passes.requeue)
	}
}

func TestWaitAndDispatch_PassesOverAHintLeftDuringABackoffOnceItEnded(t *testing.T) {
	f := newScheduleFixture()
	f.addVault("v1", 1)
	f.stream.isOpen = true
	f.wakes.WakeForSeq("v1", 7)
	<-f.wakes.WatchWakes()
	f.wakes.TakeWakes(false)
	f.clock.WaitFn = func(context.Context, time.Duration) error { return nil }
	passes := newActivePasses()
	passes.knownVaults = 1

	if _, err := waitAndDispatch(t.Context(), f.uc, schedule{lastAll: f.clock.Now(), safety: time.Hour}, passes); err != nil {
		t.Fatal(err)
	}
	if _, isStarted := passes.running["v1"]; !isStarted {
		t.Fatal("no pass over v1 started, want the hint of the backoff passed over before the next hourly round")
	}
	takePass(t, passes)
}
