package syncvault

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

// The longest Retry-After of a server that limits the calls the round honors, and the key of its warning that the
// server is away.
const (
	longestRetryAfter = 5 * time.Minute
	keyUnreachable    = "server-unreachable"
)

// fakeWakes keeps what the test names as the wakes adapter does.
type fakeWakes struct {
	mu      sync.Mutex
	pending ports.PendingWakes
	signal  chan struct{}
}

func newFakeWakes() *fakeWakes {
	return &fakeWakes{pending: ports.PendingWakes{Hinted: map[domain.VaultID]uint64{}}, signal: make(chan struct{}, 1)}
}

func (w *fakeWakes) Wake(id domain.VaultID) {
	w.mu.Lock()
	w.pending.Changed = append(w.pending.Changed, id)
	w.mu.Unlock()
	w.notify()
}

func (w *fakeWakes) WakeForSeq(id domain.VaultID, seq uint64) {
	w.mu.Lock()
	w.pending.Hinted[id] = max(w.pending.Hinted[id], seq)
	w.mu.Unlock()
	w.notify()
}

func (w *fakeWakes) notify() {
	select {
	case w.signal <- struct{}{}:
	default:
	}
}

func (w *fakeWakes) WatchWakes() <-chan struct{} { return w.signal }

func (w *fakeWakes) TakeWakes(isHintTaken bool) ports.PendingWakes {
	w.mu.Lock()
	defer w.mu.Unlock()
	taken := w.pending
	w.pending = ports.PendingWakes{Hinted: map[domain.VaultID]uint64{}}
	if !isHintTaken {
		w.pending.Hinted, taken.Hinted = taken.Hinted, map[domain.VaultID]uint64{}
	}
	return taken
}

// fakeWork says a vault holds a change to send when the test says so.
type fakeWork struct {
	mu     sync.Mutex
	vaults map[domain.VaultID]bool
	calls  int
}

func (w *fakeWork) HasWork(_ context.Context, id domain.VaultID) (bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.calls++
	return w.vaults[id], nil
}

type fakeStream struct{ isOpen bool }

func (s *fakeStream) IsStreamOpen() bool { return s.isOpen }

type fakeSignIns struct {
	mu    sync.Mutex
	count uint64
	next  chan struct{}
}

func newFakeSignIns() *fakeSignIns {
	return &fakeSignIns{next: make(chan struct{})}
}

func (s *fakeSignIns) CountSignIns() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func (s *fakeSignIns) WatchSignIn(count uint64) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count > count {
		closed := make(chan struct{})
		close(closed)
		return closed
	}
	return s.next
}

func (s *fakeSignIns) addSignIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count++
	close(s.next)
	s.next = make(chan struct{})
}

// runFixture is the loop over a real round, with fakes of the pass, the host, the links, the health items, the clock,
// the jitter, the subscription warning, the wakes, the changes of the files, the stream and the sign-ins. Its runFor moves the clock on by
// at most a second at each wait, until a wait would pass the span, and runs each step once at the first wait at or after
// its time. It runs in a synctest bubble, and a wait ends only once every pass and the loop are blocked, so a pass takes
// no time on the clock.
type runFixture struct {
	pass     *syncvaulttest.LoopPass
	host     *syncvaulttest.LoopHost
	links    *syncvaulttest.Links
	health   *syncvaulttest.LoopHealth
	clock    *syncvaulttest.LoopClock
	jitter   *syncvaulttest.Jitter
	warn     *syncvaulttest.Warner
	interval time.Duration
	wakes    *fakeWakes
	work     *fakeWork
	stream   *fakeStream
	signIns  *fakeSignIns
	uc       *RunSync
}

func newRunFixture() *runFixture {
	f := &runFixture{
		pass: &syncvaulttest.LoopPass{}, host: &syncvaulttest.LoopHost{}, links: syncvaulttest.NewLinks(), health: syncvaulttest.NewLoopHealth(),
		clock:  &syncvaulttest.LoopClock{Time: time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)},
		jitter: &syncvaulttest.Jitter{}, warn: &syncvaulttest.Warner{}, interval: time.Minute,
		wakes: newFakeWakes(), work: &fakeWork{vaults: map[domain.VaultID]bool{}}, stream: &fakeStream{}, signIns: newFakeSignIns(), uc: nil,
	}
	f.uc = NewRunSync(RunDeps{
		Round: round.NewRound(round.Deps{
			Pass: f.pass, Host: f.host, Links: f.links, Health: f.health, Warn: f.warn,
			Describe: func(err error) (string, map[string]string) { return "desc:" + err.Error(), nil },
			Report:   func(context.Context, domain.VaultID, error) {},
		}),
		Clock: f.clock, Jitter: f.jitter, Interval: func() time.Duration { return f.interval }, Wakes: f.wakes, Work: f.work, Links: f.links,
		Stream: f.stream, SignIns: f.signIns,
	})
	return f
}

func (f *runFixture) addVault(id domain.VaultID, seq uint64) {
	f.host.Vaults = append(f.host.Vaults, domain.Vault{ID: id, Name: string(id)})
	f.links.Links[id] = vaultlink.Link{RemoteVaultID: "r-" + string(id), ServerSeq: seq}
}

func (f *runFixture) countPasses() int {
	return len(f.pass.GetCalls())
}

func (f *runFixture) runRound(ctx context.Context, plan schedule, woken wake) (schedule, error) {
	return f.runRoundOver(ctx, plan, newActivePasses(), woken)
}

func (f *runFixture) runRoundOver(ctx context.Context, plan schedule, passes *activePasses, woken wake) (schedule, error) {
	var err error
	if plan, err = dispatchWake(ctx, f.uc, plan, passes, woken); err != nil {
		return plan, err
	}
	for len(passes.running) > 0 {
		d := <-passes.done
		if plan, err = finishVaultPass(ctx, f.uc, plan, passes, d); err != nil {
			return plan, err
		}
	}
	return plan, nil
}

func TestRunSyncGetBackoffAndReschedule(t *testing.T) {
	f := newRunFixture()
	f.interval = time.Minute
	f.jitter.PickFn = func(limit time.Duration) time.Duration { return limit / 2 }

	if got := f.uc.getBackoff(1); got != 90*time.Second {
		t.Fatalf("getBackoff(1) = %v, want 1m30s", got)
	}
	if got := f.uc.getBackoff(2); got != 3*time.Minute {
		t.Fatalf("getBackoff(2) = %v, want 3m", got)
	}
	if got := f.uc.getBackoff(6); got != 22*time.Minute+30*time.Second {
		t.Fatalf("getBackoff(6) = %v, want 22m30s", got)
	}
	f.interval = 40 * time.Minute
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	if got := f.uc.getBackoff(3); got != 20*time.Minute {
		t.Fatalf("getBackoff with large interval = %v, want 20m", got)
	}

	f.interval = 5 * time.Minute
	f.jitter.PickFn = func(limit time.Duration) time.Duration { return limit }
	okPlan := f.uc.reschedule(schedule{failures: 3}, false, 0)
	if okPlan.failures != 0 || okPlan.safety != 75*time.Minute {
		t.Fatalf("reschedule(false) = %+v, want no failures and the safety wait of an hour and a quarter", okPlan)
	}
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	failPlan := f.uc.reschedule(okPlan, true, 0)
	if failPlan.failures != 1 || !failPlan.next.Equal(f.clock.Now().Add(5*time.Minute)) {
		t.Fatalf("reschedule(true) = %+v", failPlan)
	}
}

func TestRunSyncPassesOverEveryVaultAtTheIntervalWhileTheStreamIsClosedAndAboutHourlyWhileItIsOpen(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false, 0)
	plan.lastAll = f.clock.Now()

	if due := f.uc.getDueTime(plan); !due.Equal(f.clock.Now().Add(time.Minute)) {
		t.Errorf("due with the stream closed = %v, want the interval", due.Sub(f.clock.Now()))
	}
	f.stream.isOpen = true
	if due := f.uc.getDueTime(plan); !due.Equal(f.clock.Now().Add(45 * time.Minute)) {
		t.Errorf("due with the stream open = %v, want three quarters of an hour at the least jitter", due.Sub(f.clock.Now()))
	}
}

func (f *runFixture) runFor(t *testing.T, span time.Duration, steps map[time.Duration]func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	start := f.clock.Now()
	done := map[time.Duration]bool{}
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		synctest.Wait()
		if err := wctx.Err(); err != nil {
			return err
		}
		elapsed := f.clock.Now().Sub(start)
		for _, at := range slices.Sorted(maps.Keys(steps)) {
			if !done[at] && elapsed >= at {
				done[at] = true
				steps[at]()
				synctest.Wait()
				if err := wctx.Err(); err != nil {
					return err
				}
			}
		}
		if elapsed+d > span {
			cancel()
			<-wctx.Done()
			return wctx.Err()
		}
		next := min(d, time.Second)
		for at := range steps {
			if !done[at] && at > elapsed && at-elapsed < next {
				next = at - elapsed
			}
		}
		f.clock.Advance(next)
		return nil
	}
	if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
}

func TestRunSyncMakesAtMostOneSafetyPassOverAnIdleVaultInAnHourWhileTheStreamIsOpen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.stream.isOpen = true

		f.runFor(t, time.Hour, nil)

		if passes := f.countPasses(); passes > 2 {
			t.Errorf("passes = %d in an hour, want the pass at start and at most one safety pass", passes)
		}
		if f.work.calls != 0 {
			t.Errorf("the files were read %d times, want none with no change of them", f.work.calls)
		}
	})
}

func TestRunSyncPassesOverAVaultAtOnceWhenItsChangeSettles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.stream.isOpen = true
		start := f.clock.Now()
		var passedAt []time.Duration
		f.pass.Run = func(context.Context, domain.VaultID) error {
			passedAt = append(passedAt, f.clock.Now().Sub(start))
			return nil
		}

		f.runFor(t, 5*time.Minute, map[time.Duration]func(){
			time.Minute: func() { f.wakes.Wake("Notes") },
			time.Minute + 10*time.Second: func() {
				f.work.mu.Lock()
				f.work.vaults["Notes"] = true
				f.work.mu.Unlock()
				f.wakes.Wake("Notes")
			},
		})

		want := []time.Duration{0, time.Minute + 10*time.Second}
		if !slices.Equal(passedAt, want) {
			t.Errorf("passes at %v, want %v: at start, none for the change before it settled, then one as it settled", passedAt, want)
		}
	})
}

func TestRunSync_BacksOffWhileTheServerIsAwayAndPassesAtEachIntervalAfterASuccess(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.jitter.PickFn = func(limit time.Duration) time.Duration { return limit }
		start := f.clock.Now()
		var passedAt []time.Duration
		var isWarned []bool
		f.pass.Run = func(context.Context, domain.VaultID) error {
			passedAt = append(passedAt, f.clock.Now().Sub(start))
			isWarned = append(isWarned, f.health.IsRaised(keyUnreachable))
			if len(passedAt) <= 2 {
				return sessiondomain.ErrUnreachable
			}
			return nil
		}

		f.runFor(t, 8*time.Minute+30*time.Second, map[time.Duration]func(){
			7*time.Minute + 30*time.Second: func() {
				f.work.mu.Lock()
				f.work.vaults["Notes"] = true
				f.work.mu.Unlock()
				f.wakes.Wake("Notes")
			},
		})

		want := []time.Duration{0, 2 * time.Minute, 6 * time.Minute, 7 * time.Minute, 7*time.Minute + 30*time.Second, 8 * time.Minute}
		if !slices.Equal(passedAt, want) {
			t.Errorf("passes at %v, want %v: 2 and 4 minutes after the failures, then at each minute whatever changed between", passedAt, want)
		}
		if wantWarned := []bool{false, true, true, false, false, false}; !slices.Equal(isWarned, wantWarned) {
			t.Errorf("warning of the server at the passes = %v, want %v: until the pass that succeeded", isWarned, wantWarned)
		}
	})
}

func TestRunSyncPassesOnceOverAVaultTheServerNamesALaterSeqOf(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.addVault("Journal", 9)
		f.stream.isOpen = true
		var seqMu sync.Mutex
		serverSeq := map[domain.VaultID]uint64{"Notes": 4, "Journal": 9}
		var initialDone sync.WaitGroup
		initialDone.Add(2)
		var initialCount atomic.Int32
		f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
			link, err := f.links.ReadLink(ctx, id)
			if err != nil {
				return err
			}
			seqMu.Lock()
			link.ServerSeq = serverSeq[id]
			seqMu.Unlock()
			err = f.links.WriteLink(ctx, id, link)
			switch initialCount.Add(1) {
			case 1, 2:
				initialDone.Done()
			case 3:
				f.wakes.WakeForSeq("Notes", 5)
			}
			return err
		}

		f.runFor(t, 5*time.Minute, map[time.Duration]func(){
			time.Minute: func() {
				initialDone.Wait()
				seqMu.Lock()
				serverSeq["Notes"] = 5
				seqMu.Unlock()
				f.wakes.WakeForSeq("Notes", 5)
				f.wakes.WakeForSeq("Notes", 5)
				f.wakes.WakeForSeq("Journal", 9)
			},
		})

		got := f.pass.GetCalls()
		if len(got) != 3 || got[2] != "Notes" {
			t.Fatalf("passes = %v, want both vaults at start and Notes once for its hint", got)
		}
		firstTwo := append([]domain.VaultID(nil), got[:2]...)
		slices.Sort(firstTwo)
		if !slices.Equal(firstTwo, []domain.VaultID{"Journal", "Notes"}) {
			t.Errorf("initial passes = %v, want Notes and Journal", got[:2])
		}
	})
}

func TestRunSyncWaitsForAHintOnlyAfterTheBackoffOfAFailedPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		start := f.clock.Now()
		var passedAt []time.Duration
		f.pass.Run = func(context.Context, domain.VaultID) error {
			passedAt = append(passedAt, f.clock.Now().Sub(start))
			if len(passedAt) == 1 {
				return sessiondomain.ErrUnreachable
			}
			return nil
		}
		f.stream.isOpen = true
		f.runFor(t, 3*time.Minute, map[time.Duration]func(){
			10 * time.Second: func() { f.wakes.WakeForSeq("Notes", 5) },
		})

		if want := []time.Duration{0, f.uc.getBackoff(1)}; !slices.Equal(passedAt, want) {
			t.Errorf("passes at %v, want the failed one and one after the backoff, at %v", passedAt, want)
		}
	})
}
func TestRunSyncWaitsTheRetryAfterOfAServerThatLimitsTheCallsBeforeItPassesAgain(t *testing.T) {
	for _, tc := range []struct {
		name       string
		retryAfter time.Duration
		want       time.Duration
	}{
		{"longer than the backoff", 4 * time.Minute, 4 * time.Minute},
		{"longer than the longest wait the plugin honors", time.Hour, longestRetryAfter},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture()
			f.addVault("v1", 0)
			f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
			passes := 0
			f.pass.Run = func(context.Context, domain.VaultID) error {
				passes++
				return sessiondomain.RateLimitedError{RetryAfter: tc.retryAfter, Cause: errors.New("too many requests")}
			}
			ctx, cancel := context.WithCancel(t.Context())
			var firstWait time.Duration
			f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
				firstWait = d
				cancel()
				<-wctx.Done()
				return wctx.Err()
			}

			if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute() = %v, want context.Canceled", err)
			}

			if firstWait != tc.want || passes != 1 {
				t.Errorf("wait = %v after %d passes, want %v after the one pass", firstWait, passes, tc.want)
			}
			if len(f.health.Reported) != 1 || !strings.Contains(f.health.Reported[0].Detail, tc.want.String()) {
				t.Errorf("reported = %+v, want the wait of %v in the detail", f.health.Reported, tc.want)
			}
		})
	}
}

func TestRunSyncPassesOnAChangeOfFilesOnlyAfterTheRetryAfterOfTheServer(t *testing.T) {
	f := newRunFixture()
	ctx, cancel := context.WithCancel(t.Context())
	f.addVault("v1", 0)
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	start := f.clock.Now()
	var passedAt []time.Duration
	f.pass.Run = func(context.Context, domain.VaultID) error {
		passedAt = append(passedAt, f.clock.Now().Sub(start))
		if len(passedAt) == 2 {
			cancel()
		}
		return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
	}
	waits := 0
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		waits++
		if waits > 1 {
			<-wctx.Done()
			return wctx.Err()
		}
		f.work.mu.Lock()
		f.work.vaults["v1"] = true
		f.work.mu.Unlock()
		f.wakes.Wake("v1")
		select {
		case <-wctx.Done():
			return wctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		f.clock.Advance(d)
		return nil
	}

	if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() = %v, want context.Canceled", err)
	}

	if len(passedAt) < 2 || passedAt[1] < 4*time.Minute {
		t.Errorf("passes at %v, want the pass of the change 4 minutes after the refused one", passedAt)
	}
}

func TestRunSyncWaitsTheRetryAfterOfALimitedVaultAfterAVaultThatFailedOtherwise(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first error
	}{
		{"after a vault that failed otherwise", errors.New("disk full")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture()
			f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}, {ID: "v2", Name: "Journal"}}
			f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
			f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
			f.pass.Run = func(_ context.Context, id domain.VaultID) error {
				if id == "v1" {
					return tc.first
				}
				return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
			}
			ctx, cancel := context.WithCancel(t.Context())
			var waitMu sync.Mutex
			var gotWait time.Duration
			f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
				waitMu.Lock()
				gotWait = d
				waitMu.Unlock()
				if d == 4*time.Minute {
					cancel()
				}
				<-wctx.Done()
				return wctx.Err()
			}

			if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute() = %v, want context.Canceled", err)
			}

			if gotWait != 4*time.Minute {
				t.Errorf("wait = %v, want the 4 minutes the server named for the second vault", gotWait)
			}
		})
	}
}

func TestRunSyncWaitsTheRetryAfterOfTheSubscriptionAfterPassesThatSucceeded(t *testing.T) {
	f := newRunFixture()
	f.addVault("v1", 0)
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.warn.Err = sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
	ctx, cancel := context.WithCancel(t.Context())
	var firstWait time.Duration
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		firstWait = d
		cancel()
		<-wctx.Done()
		return wctx.Err()
	}

	if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}

	if firstWait != 4*time.Minute {
		t.Errorf("wait = %v, want the 4 minutes the server named for the subscription", firstWait)
	}
}

func TestRunSyncPassesAgainWhenTheBackoffOfRefusedWritesEndsWhileTheStreamIsOpen(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.stream.isOpen = true
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false, 0)
	plan.lastAll = f.clock.Now()
	plan.refusals, plan.sendAt = 1, f.clock.Now().Add(2*time.Minute)

	if due := f.uc.getDueTime(plan); !due.Equal(plan.sendAt) {
		t.Errorf("due with refused writes = %v, want the end of their backoff, not the safety pass", due.Sub(f.clock.Now()))
	}
}

func TestRunSyncSendsAgainAfterTheBackoffWhenAnEarlierVaultOfANamedRoundHadItsWritesRefused(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.stream.isOpen = true
	f.addVault("Notes", 4)
	f.addVault("Journal", 4)
	f.work.vaults["Notes"], f.work.vaults["Journal"] = true, true
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		if id == "Notes" {
			return subscriptiondomain.ErrWritesRefused
		}
		return nil
	}
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false, 0)
	plan.lastAll = f.clock.Now()
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: []domain.VaultID{"Notes", "Journal"}, Hinted: nil, IsAll: false}}

	plan, err := f.runRound(t.Context(), plan, woken)
	if err != nil {
		t.Fatal(err)
	}

	if plan.refusals != 1 || !plan.sendAt.Equal(f.clock.Now().Add(time.Minute)) {
		t.Errorf("refusals = %d, send at %v, want one refusal and the send after its backoff of a minute", plan.refusals, plan.sendAt.Sub(f.clock.Now()))
	}
}

func TestRunSyncKeepsTheBackoffOfAFailedPassWhenAChangeOfFilesHasNothingToSend(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.stream.isOpen = true
	f.addVault("Notes", 4)
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false, 0)
	plan.lastAll = f.clock.Now()
	plan = f.uc.reschedule(plan, true, 0)
	retry := plan.next
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: []domain.VaultID{"Notes"}, Hinted: nil, IsAll: false}}

	plan, err := f.runRound(t.Context(), plan, woken)
	if err != nil {
		t.Fatal(err)
	}

	if passes := f.countPasses(); passes != 0 {
		t.Errorf("passes = %d, want none for a change with nothing to send", passes)
	}
	if due := f.uc.getDueTime(plan); plan.failures != 1 || !due.Equal(retry) {
		t.Errorf("failures = %d, due in %v, want the retry of the failed pass in %v", plan.failures, due.Sub(f.clock.Now()), retry.Sub(f.clock.Now()))
	}
}

func TestRunSyncSendsAtOnceWhenTheServerNamesAChangeOfTheAccountWhileWritesAreRefused(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.stream.isOpen = true
	f.addVault("Notes", 4)
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false, 0)
	plan.lastAll = f.clock.Now()
	plan.refusals, plan.sendAt = 3, f.clock.Now().Add(8*time.Minute)
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: true}}

	plan, err := f.runRound(t.Context(), plan, woken)
	if err != nil {
		t.Fatal(err)
	}

	if len(f.pass.Pulls) != 0 || len(f.pass.Calls) != 1 || plan.refusals != 0 {
		t.Errorf("pulls %v, passes %v, refusals %d; want one pass that sends at once, as after a subscription bought again", f.pass.Pulls, f.pass.Calls, plan.refusals)
	}
}

func TestRunSyncEndsBackoffAtOnceWhenASignInSucceeds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.stream.isOpen = true
		start := f.clock.Now()
		var passedAt []time.Duration
		isOffline := true
		f.pass.Run = func(context.Context, domain.VaultID) error {
			passedAt = append(passedAt, f.clock.Now().Sub(start))
			if isOffline {
				return sessiondomain.ErrUnreachable
			}
			return nil
		}

		f.runFor(t, 5*time.Minute, map[time.Duration]func(){
			10 * time.Second: func() {
				isOffline = false
				f.signIns.addSignIn()
			},
			15 * time.Second: func() {
				f.wakes.WakeForSeq("Notes", 5)
			},
		})

		want := []time.Duration{0, 10 * time.Second, 15 * time.Second}
		if !slices.Equal(passedAt, want) {
			t.Errorf("passes at %v, want %v: failed at start, recovered at once on sign-in, then passed on the hint", passedAt, want)
		}
	})
}

func TestRunSyncIgnoresSignInsWhileNotBackingOff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("Notes", 4)
		f.stream.isOpen = true

		f.runFor(t, 5*time.Minute, map[time.Duration]func(){
			10 * time.Second: func() { f.signIns.addSignIn() },
		})

		if passes := f.countPasses(); passes != 1 {
			t.Errorf("passes = %d, want only the pass at start when not backing off", passes)
		}
	})
}

func TestRunSyncHonorsRetryAfterEvenWhenASignInSucceeds(t *testing.T) {
	f := newRunFixture()
	ctx, cancel := context.WithCancel(t.Context())
	f.addVault("v1", 0)
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	start := f.clock.Now()
	var passedAt []time.Duration
	f.pass.Run = func(context.Context, domain.VaultID) error {
		passedAt = append(passedAt, f.clock.Now().Sub(start))
		if len(passedAt) == 2 {
			cancel()
		}
		return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
	}
	waits := 0
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		waits++
		if waits > 1 {
			<-wctx.Done()
			return wctx.Err()
		}
		f.signIns.addSignIn()
		select {
		case <-wctx.Done():
			return wctx.Err()
		case <-time.After(50 * time.Millisecond):
		}
		f.clock.Advance(d)
		return nil
	}

	if err := f.uc.Execute(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() = %v, want context.Canceled", err)
	}

	if len(passedAt) < 2 || passedAt[1] < 4*time.Minute {
		t.Errorf("passes at %v, want the next pass at least 4 minutes after the rate-limited one", passedAt)
	}
}

func awaitSignal(t *testing.T, ch <-chan struct{}, label string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", label)
	}
}

func TestRunSyncPushesAndPullsVaultBWhileVaultAIsBlockedInALongPass(t *testing.T) {
	f := newRunFixture()
	f.addVault("VaultA", 1)
	f.addVault("VaultB", 1)
	f.stream.isOpen = true

	vaultAStarted := make(chan struct{}, 1)
	releaseVaultA := make(chan struct{})
	vaultBPassed := make(chan struct{}, 8)
	f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
		if id == "VaultA" {
			select {
			case vaultAStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseVaultA:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		vaultBPassed <- struct{}{}
		return nil
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- f.uc.Execute(ctx) }()

	awaitSignal(t, vaultAStarted, "VaultA initial pass to start")
	awaitSignal(t, vaultBPassed, "VaultB initial pass while VaultA is blocked")

	f.work.mu.Lock()
	f.work.vaults["VaultB"] = true
	f.work.mu.Unlock()
	f.wakes.Wake("VaultB")
	awaitSignal(t, vaultBPassed, "VaultB local change pass while VaultA is blocked")

	f.wakes.WakeForSeq("VaultB", 10)
	awaitSignal(t, vaultBPassed, "VaultB server hint pass while VaultA is blocked")

	close(releaseVaultA)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
}

func TestRunSyncRerunsVaultAAfterItsCurrentPassEndsWhenWokenMidPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("VaultA", 1)
		f.stream.isOpen = true

		firstStarted := make(chan struct{}, 1)
		releaseFirst := make(chan struct{})
		secondPassed := make(chan struct{}, 1)
		var inFlight atomic.Int32
		var maxInFlight atomic.Int32
		var calls atomic.Int32

		f.pass.Run = func(ctx context.Context, _ domain.VaultID) error {
			cur := inFlight.Add(1)
			defer inFlight.Add(-1)
			for {
				prev := maxInFlight.Load()
				if cur <= prev || maxInFlight.CompareAndSwap(prev, cur) {
					break
				}
			}
			if calls.Add(1) == 1 {
				firstStarted <- struct{}{}
				select {
				case <-releaseFirst:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			select {
			case secondPassed <- struct{}{}:
			default:
			}
			return nil
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- f.uc.Execute(ctx) }()

		awaitSignal(t, firstStarted, "VaultA first pass to start")
		f.wakes.WakeForSeq("VaultA", 10)
		synctest.Wait()
		close(releaseFirst)
		awaitSignal(t, secondPassed, "VaultA requeued pass after first ends")

		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() = %v, want context.Canceled", err)
		}
		if got := maxInFlight.Load(); got != 1 {
			t.Errorf("max concurrent passes on VaultA = %d, want 1", got)
		}
	})
}

func TestRunSyncRunsPeriodicPassForVaultBWhileVaultAIsBlockedInALongPass(t *testing.T) {
	f := newRunFixture()
	f.addVault("VaultA", 1)
	f.addVault("VaultB", 1)

	vaultAStarted := make(chan struct{}, 1)
	releaseVaultA := make(chan struct{})
	vaultBPassed := make(chan struct{}, 8)
	f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
		if id == "VaultA" {
			select {
			case vaultAStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseVaultA:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		vaultBPassed <- struct{}{}
		return nil
	}

	waitReady := make(chan time.Duration, 4)
	advance := make(chan struct{}, 4)
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		select {
		case waitReady <- d:
		default:
		}
		select {
		case <-advance:
			f.clock.Advance(d)
			return nil
		case <-wctx.Done():
			return wctx.Err()
		}
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- f.uc.Execute(ctx) }()

	awaitSignal(t, vaultAStarted, "VaultA initial pass to start")
	awaitSignal(t, vaultBPassed, "VaultB initial pass")

	select {
	case d := <-waitReady:
		if d != f.interval {
			t.Fatalf("periodic wait = %v, want %v", d, f.interval)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for periodic timer")
	}
	advance <- struct{}{}
	awaitSignal(t, vaultBPassed, "VaultB periodic pass while VaultA is blocked")

	close(releaseVaultA)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
}

func TestRunSyncHonorsRateLimitOnVaultBWhileVaultAIsBlockedInALongPass(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("VaultA", 1)
		f.addVault("VaultB", 1)
		f.stream.isOpen = true

		vaultAStarted := make(chan struct{}, 1)
		releaseVaultA := make(chan struct{})
		var vaultBCalls atomic.Int32
		vaultBSecond := make(chan struct{}, 1)
		f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
			if id == "VaultA" {
				select {
				case vaultAStarted <- struct{}{}:
				default:
				}
				select {
				case <-releaseVaultA:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			if vaultBCalls.Add(1) == 1 {
				return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
			}
			select {
			case vaultBSecond <- struct{}{}:
			default:
			}
			return nil
		}

		retryWait := make(chan time.Duration, 1)
		releaseRetry := make(chan struct{})
		f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
			if d == 4*time.Minute {
				select {
				case retryWait <- d:
				default:
				}
				select {
				case <-releaseRetry:
					f.clock.Advance(d)
					return nil
				case <-wctx.Done():
					return wctx.Err()
				}
			}
			<-wctx.Done()
			return wctx.Err()
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- f.uc.Execute(ctx) }()

		awaitSignal(t, vaultAStarted, "VaultA initial pass to start")
		select {
		case d := <-retryWait:
			if d != 4*time.Minute {
				t.Fatalf("retry wait = %v, want 4m", d)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for rate-limit wait")
		}

		f.work.mu.Lock()
		f.work.vaults["VaultB"] = true
		f.work.mu.Unlock()
		f.wakes.Wake("VaultB")
		synctest.Wait()
		if got := vaultBCalls.Load(); got != 1 {
			t.Fatalf("VaultB passes during rate-limit window = %d, want 1", got)
		}

		close(releaseRetry)
		awaitSignal(t, vaultBSecond, "VaultB pass after rate-limit wait")

		close(releaseVaultA)
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() = %v, want context.Canceled", err)
		}
	})
}

func TestRunSyncReturnsCleanlyWhenContextCancelsAsPassCompletes(t *testing.T) {
	for range 20 {
		f := newRunFixture()
		f.addVault("VaultA", 1)
		f.addVault("VaultB", 1)
		f.stream.isOpen = true

		vaultBPassed := make(chan struct{}, 1)
		releaseVaultA := make(chan struct{})
		f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
			if id == "VaultA" {
				select {
				case <-releaseVaultA:
					return nil
				case <-ctx.Done():
					return ctx.Err()
				}
			}
			select {
			case vaultBPassed <- struct{}{}:
			default:
			}
			return nil
		}

		waitEntered := make(chan struct{}, 1)
		f.clock.WaitFn = func(wctx context.Context, _ time.Duration) error {
			select {
			case waitEntered <- struct{}{}:
			default:
			}
			<-wctx.Done()
			return wctx.Err()
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- f.uc.Execute(ctx) }()

		awaitSignal(t, vaultBPassed, "VaultB initial pass")
		awaitSignal(t, waitEntered, "waitEvent to enter Clock.Wait")
		close(releaseVaultA)
		cancel()

		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Execute() = %v, want context.Canceled", err)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("Execute() hung on shutdown after pass completed concurrently with cancel")
		}
	}
}

func TestRunSyncPreservesBackoffWhenSiblingVaultSucceeds(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.addVault("VaultA", 1)
	f.addVault("VaultB", 1)
	vaultAFailed := make(chan struct{})
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		if id == "VaultA" {
			defer close(vaultAFailed)
			return errors.New("disk full")
		}
		<-vaultAFailed
		return nil
	}

	plan := schedule{lastAll: f.clock.Now()}
	plan, err := f.runRound(t.Context(), plan, newTimerWake())
	if err != nil {
		t.Fatal(err)
	}

	if plan.failures != 1 {
		t.Fatalf("failures = %d, want 1 while VaultA failed", plan.failures)
	}
	if due := f.uc.getDueTime(plan); !due.Equal(plan.next) {
		t.Errorf("due = %v, want failure backoff %v", due, plan.next)
	}
}

func TestRunSyncDoesNotBusyLoopHealthyVaultWhileFailedVaultRetryIsRunning(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.addVault("VaultA", 1)
	f.addVault("VaultB", 1)

	var vaultACalls atomic.Int32
	var vaultBCalls atomic.Int32
	vaultAFailed := make(chan struct{})
	vaultBFirstDone := make(chan struct{})
	retryStarted := make(chan struct{}, 1)
	releaseRetry := make(chan struct{})
	vaultBRetryPassed := make(chan struct{}, 1)
	f.pass.Run = func(ctx context.Context, id domain.VaultID) error {
		if id == "VaultA" {
			if vaultACalls.Add(1) == 1 {
				defer close(vaultAFailed)
				return errors.New("disk full")
			}
			select {
			case retryStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseRetry:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		if vaultBCalls.Add(1) == 1 {
			<-vaultAFailed
			defer close(vaultBFirstDone)
			return nil
		}
		select {
		case vaultBRetryPassed <- struct{}{}:
		default:
		}
		return nil
	}

	var advancedFirst atomic.Bool
	secondWaitEntered := make(chan time.Duration, 1)
	f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
		select {
		case <-vaultBFirstDone:
		case <-wctx.Done():
			return wctx.Err()
		}
		select {
		case <-wctx.Done():
			return wctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
		if advancedFirst.CompareAndSwap(false, true) {
			f.clock.Advance(d)
			return nil
		}
		select {
		case secondWaitEntered <- d:
		default:
		}
		<-wctx.Done()
		return wctx.Err()
	}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- f.uc.Execute(ctx) }()

	awaitSignal(t, retryStarted, "VaultA retry pass to start")
	awaitSignal(t, vaultBRetryPassed, "VaultB pass during retry round")
	select {
	case d := <-secondWaitEntered:
		if d != f.interval {
			t.Errorf("wait while VaultA retry is running = %v, want %v", d, f.interval)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for loop to enter Clock.Wait instead of busy-looping VaultB")
	}
	if got := vaultBCalls.Load(); got != 2 {
		t.Errorf("VaultB passes = %d, want 2 (initial and one retry round)", got)
	}

	close(releaseRetry)
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
}

func TestRunSyncConsumesSignInOnceWhileLongRetryPassIsRunning(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		f := newRunFixture()
		f.addVault("VaultA", 1)
		f.stream.isOpen = true

		var calls atomic.Int32
		retryStarted := make(chan struct{}, 1)
		releaseRetry := make(chan struct{})
		f.pass.Run = func(ctx context.Context, _ domain.VaultID) error {
			if calls.Add(1) == 1 {
				return sessiondomain.ErrUnreachable
			}
			select {
			case retryStarted <- struct{}{}:
			default:
			}
			select {
			case <-releaseRetry:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		waitEntered := make(chan struct{}, 1)
		f.clock.WaitFn = func(wctx context.Context, _ time.Duration) error {
			select {
			case waitEntered <- struct{}{}:
			default:
			}
			<-wctx.Done()
			return wctx.Err()
		}

		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- f.uc.Execute(ctx) }()

		awaitSignal(t, waitEntered, "backoff wait after initial failure")
		f.signIns.addSignIn()
		awaitSignal(t, retryStarted, "retry pass triggered by sign-in")
		synctest.Wait()

		close(releaseRetry)
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() = %v, want context.Canceled", err)
		}
		if f.host.Calls > 2 {
			t.Errorf("GetVaults calls = %d, want at most 2 (initial and one sign-in retry)", f.host.Calls)
		}
	})
}

func TestRunSyncCountsOneFailurePerFailedAllVaultRound(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	f.addVault("VaultA", 1)
	f.addVault("VaultB", 1)
	f.addVault("VaultC", 1)
	f.pass.Run = func(context.Context, domain.VaultID) error {
		return sessiondomain.ErrUnreachable
	}

	plan, err := f.runRound(t.Context(), schedule{lastAll: f.clock.Now()}, newTimerWake())
	if err != nil {
		t.Fatal(err)
	}

	if plan.failures != 1 {
		t.Errorf("failures after 3 vaults failed in one round = %d, want 1", plan.failures)
	}
}

func TestRunSync_ReadsTheSubscriptionOnceForARoundOverEveryVault(t *testing.T) {
	f := newRunFixture()
	f.addVault("Notes", 0)
	f.addVault("Journal", 0)

	if _, err := f.runRound(t.Context(), schedule{}, newTimerWake()); err != nil {
		t.Fatal(err)
	}

	if f.warn.Calls != 1 {
		t.Errorf("subscription reads = %d, want 1 for the round over both vaults", f.warn.Calls)
	}
}

func TestRunSync_BacksOffFurtherWhileTheSubscriptionReadKeepsFailing(t *testing.T) {
	f := newRunFixture()
	f.addVault("Notes", 0)
	f.warn.Err = errors.New("read the subscription: the server failed")
	passes := newActivePasses()

	plan := schedule{}
	for at := range 2 {
		var err error
		if plan, err = f.runRoundOver(t.Context(), plan, passes, newTimerWake()); err != nil {
			t.Fatalf("round %d: %v", at+1, err)
		}
	}

	if plan.failures != 2 {
		t.Errorf("failures = %d, want 2 after two failed reads", plan.failures)
	}
	if f.warn.Calls != 2 {
		t.Errorf("subscription reads = %d, want 2", f.warn.Calls)
	}
}

func raiseSubscriptionWarning(t *testing.T, f *runFixture) {
	t.Helper()
	if err := f.health.Report(t.Context(), health.Item{Key: subscriptiondomain.WarningKey, Severity: health.Error, Text: "Subscription ended"}); err != nil {
		t.Fatal(err)
	}
}

func TestRunSync_ReadsTheSubscriptionAgainWhileItsWarningIsRaisedInARoundThatReadNone(t *testing.T) {
	for _, one := range []struct {
		name    string
		prepare func(f *runFixture)
	}{
		{name: "no vault", prepare: func(*runFixture) {}},
		{name: "no connected vault", prepare: func(f *runFixture) { f.host.Vaults = []domain.Vault{{ID: "Notes", Name: "Notes"}} }},
		{name: "a failed vault", prepare: func(f *runFixture) {
			f.addVault("Notes", 0)
			f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("disk full") }
		}},
	} {
		f := newRunFixture()
		one.prepare(f)

		if _, err := f.runRound(t.Context(), schedule{}, newTimerWake()); err != nil {
			t.Fatal(err)
		}
		if f.warn.Calls != 0 {
			t.Errorf("%s: %d subscription reads without the warning, want none", one.name, f.warn.Calls)
		}
		raiseSubscriptionWarning(t, f)
		if _, err := f.runRound(t.Context(), schedule{}, newTimerWake()); err != nil {
			t.Fatal(err)
		}
		if f.warn.Calls != 1 {
			t.Errorf("%s: %d subscription reads with the warning raised, want 1", one.name, f.warn.Calls)
		}
	}
}

func TestRunSync_KeepsTheScheduleWhenTheSubscriptionReadOfARoundWithoutAConnectedVaultFails(t *testing.T) {
	f := newRunFixture()
	raiseSubscriptionWarning(t, f)
	f.warn.Err = errors.New("the server failed")

	plan, err := f.runRound(t.Context(), schedule{}, newTimerWake())
	if err != nil {
		t.Fatal(err)
	}

	if plan.failures != 0 {
		t.Errorf("failures = %d, want none", plan.failures)
	}
	if len(f.health.Reported) != 1 {
		t.Errorf("reported = %+v, want only the subscription warning", f.health.Reported)
	}
}

func TestRunSync_WaitsTheRetryAfterOfTheServerBeforeItReadsTheSubscriptionAgain(t *testing.T) {
	f := newRunFixture()
	raiseSubscriptionWarning(t, f)
	f.warn.Err = sessiondomain.RateLimitedError{RetryAfter: 2 * time.Minute, Cause: nil}

	plan, err := f.runRound(t.Context(), schedule{}, newTimerWake())
	if err != nil {
		t.Fatal(err)
	}
	if want := f.clock.Now().Add(2 * time.Minute); !plan.retryAt.Equal(want) {
		t.Fatalf("retryAt = %v, want %v", plan.retryAt, want)
	}
	if _, err := f.runRound(t.Context(), plan, newTimerWake()); err != nil {
		t.Fatal(err)
	}

	if f.warn.Calls != 1 {
		t.Errorf("subscription reads = %d, want none before the wait of the server ends", f.warn.Calls)
	}
}
