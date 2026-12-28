package syncvault

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// answeredWork answers HasWork with what the test set for each vault, and the error of a vault it cannot look at.
type answeredWork struct {
	vaults map[domain.VaultID]bool
	errs   map[domain.VaultID]error
}

func (w answeredWork) HasWork(_ context.Context, id domain.VaultID) (bool, error) {
	return w.vaults[id], w.errs[id]
}

func TestHasIdleVault_HasOneBeforeAnyPassRuns(t *testing.T) {
	if !newActivePasses().hasIdleVault() {
		t.Error("hasIdleVault() with no pass running = false, want true")
	}
}

func TestPickVaults_PicksEveryVaultWithASeqBelowTheSeqTheServerNamed(t *testing.T) {
	f := newRunFixture()
	pending := ports.PendingWakes{Hinted: map[domain.VaultID]uint64{}}
	for n := range 30 {
		id := domain.VaultID(fmt.Sprintf("current-%02d", n))
		f.addVault(id, 7)
		pending.Hinted[id] = 7
	}
	f.addVault("behind", 3)
	pending.Hinted["behind"] = 7

	picked, isChangePicked := pickVaults(t.Context(), &f.uc.deps, pending)
	if !slices.Equal(picked, []domain.VaultID{"behind"}) || isChangePicked {
		t.Errorf("pickVaults() = (%v, %v), want ([behind], false)", picked, isChangePicked)
	}
}

func TestPickVaults_CountsAChangeOfAVaultTheServerAlsoNamed(t *testing.T) {
	f := newRunFixture()
	f.addVault("v1", 3)
	pending := ports.PendingWakes{Changed: []domain.VaultID{"v1"}, Hinted: map[domain.VaultID]uint64{"v1": 7}}

	picked, isChangePicked := pickVaults(t.Context(), &f.uc.deps, pending)
	if !slices.Equal(picked, []domain.VaultID{"v1"}) || !isChangePicked {
		t.Errorf("pickVaults() = (%v, %v), want ([v1], true)", picked, isChangePicked)
	}
}

func TestPickVaults_PicksTheChangedVaultsWithWorkOrWhoseWorkIsUnknown(t *testing.T) {
	f := newRunFixture()
	f.uc.deps.Work = answeredWork{
		vaults: map[domain.VaultID]bool{"busy": true},
		errs:   map[domain.VaultID]error{"unknown": errors.New("the files cannot be listed")},
	}
	pending := ports.PendingWakes{Changed: []domain.VaultID{"idle", "busy", "unknown"}, Hinted: nil}

	picked, isChangePicked := pickVaults(t.Context(), &f.uc.deps, pending)
	if !slices.Equal(picked, []domain.VaultID{"busy", "unknown"}) || !isChangePicked {
		t.Errorf("pickVaults() = (%v, %v), want ([busy unknown], true)", picked, isChangePicked)
	}
}

func TestSignIns_AreNoneWithoutASource(t *testing.T) {
	if got := countSignIns(nil); got != 0 {
		t.Errorf("countSignIns(nil) = %d, want 0", got)
	}
	if got := watchSignIn(nil, true, 0); got != nil {
		t.Errorf("watchSignIn(nil) = %v, want no channel", got)
	}
}

func TestHasPendingWakes_ReportsWhetherAnythingWasNamed(t *testing.T) {
	for _, one := range []struct {
		pending ports.PendingWakes
		want    bool
	}{
		{pending: ports.PendingWakes{Changed: nil, Hinted: map[domain.VaultID]uint64{}, IsAll: false}, want: false},
		{pending: ports.PendingWakes{Changed: []domain.VaultID{"v1"}, Hinted: nil, IsAll: false}, want: true},
		{pending: ports.PendingWakes{Changed: nil, Hinted: map[domain.VaultID]uint64{"v1": 3}, IsAll: false}, want: true},
		{pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: true}, want: true},
	} {
		if got := hasPendingWakes(one.pending); got != one.want {
			t.Errorf("hasPendingWakes(%+v) = %v, want %v", one.pending, got, one.want)
		}
	}
}

func TestGetWaitStep_WaitsUntilTheDueTimeAndAtMostTheIntervalOnlyWhileNothingFailedAndTheStreamIsOpen(t *testing.T) {
	for _, one := range []struct {
		failures int
		isOpen   bool
		want     time.Duration
	}{
		{failures: 0, isOpen: true, want: time.Minute},
		{failures: 0, isOpen: false, want: time.Hour},
		{failures: 1, isOpen: true, want: time.Hour},
	} {
		f := newRunFixture()
		f.stream.isOpen = one.isOpen
		plan := schedule{failures: one.failures}

		step, isDue := getWaitStep(&f.uc.deps, plan, f.clock.Now().Add(time.Hour), nil)
		if step != one.want || isDue {
			t.Errorf("getWaitStep() after %d failures with the stream open %v = (%v, %v), want (%v, false)", one.failures, one.isOpen, step, isDue, one.want)
		}
	}
}

func TestGetWaitStep_IsDueAtTheDueTimeOrOnceASignInSucceeded(t *testing.T) {
	f := newRunFixture()
	signedIn := make(chan struct{})
	close(signedIn)

	if step, isDue := getWaitStep(&f.uc.deps, schedule{}, f.clock.Now(), nil); step != 0 || !isDue {
		t.Errorf("getWaitStep() at the due time = (%v, %v), want (0, true)", step, isDue)
	}
	if step, isDue := getWaitStep(&f.uc.deps, schedule{}, f.clock.Now().Add(time.Hour), signedIn); step != 0 || !isDue {
		t.Errorf("getWaitStep() after a sign-in = (%v, %v), want (0, true)", step, isDue)
	}
}

func TestTakeWaitOutcome_WakesOnTheTimerAfterASignInAndOnWhatWasNamedOtherwise(t *testing.T) {
	f := newRunFixture()

	if woken, isWoken := takeWaitOutcome(&f.uc.deps, waitSignedIn, true); !woken.isTimer || !isWoken {
		t.Errorf("takeWaitOutcome(signed in) = (%+v, %v), want a timer wake", woken, isWoken)
	}
	if woken, isWoken := takeWaitOutcome(&f.uc.deps, waitWoken, false); woken.isTimer || isWoken {
		t.Errorf("takeWaitOutcome(woken with nothing named) = (%+v, %v), want no wake", woken, isWoken)
	}
	for _, outcome := range []waitOutcome{waitElapsed, waitPassComplete} {
		if woken, isWoken := takeWaitOutcome(&f.uc.deps, outcome, false); woken.isTimer || isWoken {
			t.Errorf("takeWaitOutcome(%d) = (%+v, %v), want no wake", outcome, woken, isWoken)
		}
	}
}

func TestWaitRetry_ReturnsTheErrorOfTheWait(t *testing.T) {
	f := newRunFixture()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	finished, err := waitRetry(ctx, f.clock, time.Minute, make(chan passResult))
	if finished != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("waitRetry() = (%v, %v), want (nil, context.Canceled)", finished, err)
	}
}

func TestWaitEvent_ReturnsTheErrorOfTheClock(t *testing.T) {
	f := newRunFixture()
	stopped := errors.New("the clock stopped")
	f.clock.WaitFn = func(context.Context, time.Duration) error { return stopped }

	result, err := waitEvent(t.Context(), &f.uc.deps, time.Minute, true, nil, make(chan passResult))
	if result.outcome != waitElapsed || !errors.Is(err, stopped) {
		t.Errorf("waitEvent() = (%+v, %v), want elapsed and %v", result, err, stopped)
	}
}

func TestWaitEvent_EndsOnASignInAndReturnsAnErrorTheClockEndsWith(t *testing.T) {
	for _, one := range []struct {
		end, want error
	}{
		{end: context.Canceled, want: nil},
		{end: errors.New("the clock stopped"), want: errors.New("the clock stopped")},
	} {
		f := newRunFixture()
		f.clock.WaitFn = func(ctx context.Context, _ time.Duration) error {
			<-ctx.Done()
			return one.end
		}
		signedIn := make(chan struct{})
		close(signedIn)

		result, err := waitEvent(t.Context(), &f.uc.deps, time.Minute, true, signedIn, make(chan passResult))
		if result.outcome != waitSignedIn || fmt.Sprint(err) != fmt.Sprint(one.want) {
			t.Errorf("waitEvent() with the clock ending in %v = (%+v, %v), want signed in and %v", one.end, result, err, one.want)
		}
	}
}

func TestWaitForPassOrWake_ReturnsTheCancelOfItsContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	result, err := waitForPassOrWake(ctx, nil, nil, nil)
	if result.outcome != waitElapsed || result.result != nil || !errors.Is(err, context.Canceled) {
		t.Errorf("waitForPassOrWake() = (%+v, %v), want elapsed and context.Canceled", result, err)
	}
}

func TestPruneRemovedVaults_ForgetsTheFailedAndRefusedVaultsNoLongerListed(t *testing.T) {
	listed := []domain.Vault{{ID: "first"}, {ID: "kept"}}
	for _, one := range []struct {
		name                    string
		failed, refused         []domain.VaultID
		wantFailed, wantRefused []domain.VaultID
	}{
		{name: "failed", failed: []domain.VaultID{"gone"}},
		{name: "refused", refused: []domain.VaultID{"gone"}},
		{
			name: "both", failed: []domain.VaultID{"gone", "gone too", "kept"}, refused: []domain.VaultID{"gone", "gone too", "kept"},
			wantFailed: []domain.VaultID{"kept"}, wantRefused: []domain.VaultID{"kept"},
		},
	} {
		passes := newActivePasses()
		for _, id := range one.failed {
			passes.failed[id] = struct{}{}
		}
		for _, id := range one.refused {
			passes.refused[id] = struct{}{}
		}

		pruneRemovedVaults(passes, listed)

		if got := slices.Sorted(maps.Keys(passes.failed)); !slices.Equal(got, one.wantFailed) {
			t.Errorf("%s: failed = %v, want %v", one.name, got, one.wantFailed)
		}
		if got := slices.Sorted(maps.Keys(passes.refused)); !slices.Equal(got, one.wantRefused) {
			t.Errorf("%s: refused = %v, want %v", one.name, got, one.wantRefused)
		}
	}
}

func TestAddPendingVault_KeepsAChangeNamedWhileThePassRan(t *testing.T) {
	passes := newActivePasses()
	vault := domain.Vault{ID: "v1"}

	addPendingVault(passes, vault, ports.PendingWakes{Changed: []domain.VaultID{"v1"}, Hinted: nil})
	if !passes.requeue["v1"].isChange {
		t.Fatalf("pending = %+v, want the change", passes.requeue["v1"])
	}
	addPendingVault(passes, vault, ports.PendingWakes{Changed: []domain.VaultID{"v2"}, Hinted: map[domain.VaultID]uint64{"v1": 4}})
	if got := passes.requeue["v1"]; !got.isChange || got.hintSeq != 4 {
		t.Errorf("pending = %+v, want the change kept and the seq 4", got)
	}
}

func TestReadSubscription_ReturnsTheErrorOfTheRead(t *testing.T) {
	f := newRunFixture()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	passes := newActivePasses()
	passes.isReadFailed = true

	if _, isFailed, err := readSubscription(ctx, f.uc, schedule{}, passes, true); isFailed || !errors.Is(err, context.Canceled) {
		t.Errorf("readSubscription() = (%v, %v), want context.Canceled", isFailed, err)
	}
	if !passes.isReadFailed {
		t.Error("isReadFailed = false, want the failure of the last read kept")
	}
}

func TestReadSubscription_WarnsOfAServerThatLimitsTheRead(t *testing.T) {
	f := newRunFixture()
	f.warn.Err = sessiondomain.RateLimitedError{RetryAfter: 3 * time.Minute, Cause: errors.New("too many calls")}

	plan, isFailed, err := readSubscription(t.Context(), f.uc, schedule{}, newActivePasses(), true)
	if !isFailed || err != nil || plan.failures != 1 {
		t.Fatalf("readSubscription() = (%+v, %v, %v), want a failed read", plan, isFailed, err)
	}
	if len(f.health.Reported) != 1 || !strings.Contains(f.health.Reported[0].Detail, "limits the calls") {
		t.Errorf("reported = %+v, want the warning of the limited read", f.health.Reported)
	}
}

func TestReadSubscription_ReturnsTheErrorOfTheWarningOfALimitedRead(t *testing.T) {
	f := newRunFixture()
	f.warn.Err = sessiondomain.RateLimitedError{RetryAfter: 3 * time.Minute, Cause: errors.New("too many calls")}
	refused := errors.New("the host refuses the warning")
	f.health.ReportErr = refused

	if _, isFailed, err := readSubscription(t.Context(), f.uc, schedule{}, newActivePasses(), true); !isFailed || !errors.Is(err, refused) {
		t.Errorf("readSubscription() = (%v, %v), want failed with %v", isFailed, err, refused)
	}
}
