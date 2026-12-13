package syncvault

import (
	"context"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// steppedRun drives the loop one pass at a time: each pass over a vault blocks until the test ends it with an error.
type steppedRun struct {
	t      *testing.T
	f      *runFixture
	ends   map[domain.VaultID]chan error
	passes *activePasses
	plan   schedule
}

func newSteppedRun(t *testing.T, f *runFixture) *steppedRun {
	t.Helper()
	r := &steppedRun{t: t, f: f, ends: map[domain.VaultID]chan error{}, passes: newActivePasses(), plan: schedule{lastAll: f.clock.Now()}}
	for _, vault := range f.host.Vaults {
		r.ends[vault.ID] = make(chan error)
	}
	f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
		select {
		case err := <-r.ends[id]:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	t.Cleanup(r.passes.drain)
	return r
}

func (r *steppedRun) dispatch(woken wake) {
	r.t.Helper()
	plan, err := dispatchWake(r.t.Context(), r.f.uc, r.plan, r.passes, woken)
	if err != nil {
		r.t.Fatal(err)
	}
	r.plan = plan
}

func (r *steppedRun) endPass(id domain.VaultID, passErr error) {
	r.t.Helper()
	if !r.isRunning(id) {
		r.t.Fatalf("no pass over %s is running", id)
	}
	r.ends[id] <- passErr
	d := <-r.passes.done
	if d.vault.ID != id {
		r.t.Fatalf("ended pass over %s, want %s", d.vault.ID, id)
	}
	plan, err := finishVaultPass(r.t.Context(), r.f.uc, r.plan, r.passes, d)
	if err != nil {
		r.t.Fatal(err)
	}
	r.plan = plan
}

func (r *steppedRun) isRunning(id domain.VaultID) bool {
	_, isRunning := r.passes.running[id]
	return isRunning
}

func newChangeWake(id domain.VaultID) wake {
	return wake{isTimer: false, pending: ports.PendingWakes{Changed: []domain.VaultID{id}, Hinted: nil, IsAll: false}}
}

func newHintWake(id domain.VaultID, seq uint64) wake {
	return wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: map[domain.VaultID]uint64{id: seq}, IsAll: false}}
}

func TestRunSyncBacksOffLongerWhenJournalFailsAgainWhileNotesIsInItsFirstPass(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(time.Duration) time.Duration { return 0 }
	f.addVault("Notes", 1)
	f.addVault("Journal", 1)
	run := newSteppedRun(t, f)

	run.dispatch(newTimerWake())
	run.endPass("Journal", sessiondomain.ErrUnreachable)
	f.clock.Advance(run.plan.next.Sub(f.clock.Now()))
	run.dispatch(newTimerWake())
	run.endPass("Journal", sessiondomain.ErrUnreachable)

	if run.plan.failures != 2 {
		t.Errorf("failures = %d, want 2 after Journal failed in two rounds", run.plan.failures)
	}
	if wait, want := run.plan.next.Sub(f.clock.Now()), f.uc.getBackoff(2); wait != want {
		t.Errorf("next pass in %v, want the doubled backoff of %v", wait, want)
	}
}

func TestRunSyncBacksOffLongerWhenJournalHasItsWritesRefusedAgainWhileNotesIsInItsFirstPass(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(time.Duration) time.Duration { return 0 }
	f.addVault("Notes", 1)
	f.addVault("Journal", 1)
	run := newSteppedRun(t, f)

	run.dispatch(newTimerWake())
	run.endPass("Journal", subscriptiondomain.ErrWritesRefused)
	f.clock.Advance(run.plan.sendAt.Sub(f.clock.Now()))
	run.dispatch(newTimerWake())
	run.endPass("Journal", subscriptiondomain.ErrWritesRefused)

	if run.plan.refusals != 2 {
		t.Errorf("refusals = %d, want 2 after Journal had its writes refused in two rounds", run.plan.refusals)
	}
	if wait, want := run.plan.sendAt.Sub(f.clock.Now()), f.uc.getBackoff(2); wait != want {
		t.Errorf("sends again in %v, want the doubled backoff of %v", wait, want)
	}
}

func TestRunSyncWaitsForTheBackoffBeforeAHintTheServerSentDuringAPassThatFailed(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(time.Duration) time.Duration { return 0 }
	f.addVault("Notes", 1)
	run := newSteppedRun(t, f)

	run.dispatch(newTimerWake())
	run.dispatch(newHintWake("Notes", 10))
	run.endPass("Notes", sessiondomain.ErrUnreachable)

	if run.isRunning("Notes") {
		t.Fatal("Notes passes again at once, want the hint to wait for the backoff of the failed pass")
	}
	f.clock.Advance(run.plan.next.Sub(f.clock.Now()))
	dispatchRequeuedVaults(t.Context(), f.uc, run.plan, run.passes)
	if !run.isRunning("Notes") {
		t.Error("Notes does not pass after the backoff, want the hint of the server passed over")
	}
}

func TestRunSyncKeepsTheRefusedWritesOfNotesWhenARoundThatSkippedNotesSucceeds(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(time.Duration) time.Duration { return 0 }
	f.addVault("Notes", 1)
	f.addVault("Journal", 1)
	f.work.vaults["Notes"] = true
	run := newSteppedRun(t, f)

	run.dispatch(newChangeWake("Notes"))
	run.dispatch(newTimerWake())
	run.endPass("Notes", subscriptiondomain.ErrWritesRefused)
	sendAt := run.plan.sendAt
	run.endPass("Journal", nil)

	if run.plan.refusals != 1 || !run.plan.sendAt.Equal(sendAt) {
		t.Errorf("refusals = %d, sends again in %v, want the refusal of Notes kept until %v", run.plan.refusals, run.plan.sendAt.Sub(f.clock.Now()), sendAt.Sub(f.clock.Now()))
	}
	for _, key := range f.health.Cleared {
		if key == subscriptiondomain.RefusedKey {
			t.Error("the refused-writes warning was cleared, want it kept while Notes has its writes refused")
		}
	}
	if isSendingAllowed(f.uc, run.plan, false) {
		t.Error("a change of files may send before the refusal ends, want it to only pull")
	}
}
