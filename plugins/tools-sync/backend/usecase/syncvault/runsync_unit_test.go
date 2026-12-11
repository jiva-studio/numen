package syncvault

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/syncvaulttest"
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
// its time.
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
			Describe: func(err error) string { return "desc:" + err.Error() },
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
	return len(f.pass.Calls)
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
	okPlan := f.uc.reschedule(schedule{failures: 3}, false)
	if okPlan.failures != 0 || okPlan.safety != 75*time.Minute {
		t.Fatalf("reschedule(false) = %+v, want no failures and the safety wait of an hour and a quarter", okPlan)
	}
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	failPlan := f.uc.reschedule(okPlan, true)
	if failPlan.failures != 1 || !failPlan.next.Equal(f.clock.Now().Add(5*time.Minute)) {
		t.Fatalf("reschedule(true) = %+v", failPlan)
	}
}

func TestRunSyncPassesOverEveryVaultAtTheIntervalWhileTheStreamIsClosedAndAboutHourlyWhileItIsOpen(t *testing.T) {
	f := newRunFixture()
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false)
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
		elapsed := f.clock.Now().Sub(start)
		for _, at := range slices.Sorted(maps.Keys(steps)) {
			if !done[at] && elapsed >= at {
				done[at] = true
				steps[at]()
				select {
				case <-wctx.Done():
					return wctx.Err()
				case <-time.After(20 * time.Millisecond):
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
}

func TestRunSyncPassesOverAVaultAtOnceWhenItsChangeSettles(t *testing.T) {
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
}

func TestRunSyncPassesOnceOverAVaultTheServerNamesALaterSeqOf(t *testing.T) {
	f := newRunFixture()
	f.addVault("Notes", 4)
	f.addVault("Journal", 9)
	f.stream.isOpen = true
	serverSeq := map[domain.VaultID]uint64{"Notes": 4, "Journal": 9}
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		link := f.links.Links[id]
		link.ServerSeq = serverSeq[id]
		f.links.Links[id] = link
		return nil
	}

	f.runFor(t, 5*time.Minute, map[time.Duration]func(){
		time.Minute: func() {
			serverSeq["Notes"] = 5
			f.wakes.WakeForSeq("Notes", 5)
			f.wakes.WakeForSeq("Notes", 5)
			f.wakes.WakeForSeq("Journal", 9)
		},
		2 * time.Minute: func() { f.wakes.WakeForSeq("Notes", 5) },
	})

	if got := f.pass.Calls; !slices.Equal(got, []domain.VaultID{"Notes", "Journal", "Notes"}) {
		t.Errorf("passes = %v, want both vaults at start and Notes once for its hint", got)
	}
}

func TestRunSyncWaitsForAHintOnlyAfterTheBackoffOfAFailedPass(t *testing.T) {
	f := newRunFixture()
	f.addVault("Notes", 4)
	f.pass.Run = func(context.Context, domain.VaultID) error {
		if len(f.pass.Calls) == 1 {
			return sessiondomain.ErrUnreachable
		}
		return nil
	}
	f.stream.isOpen = true
	f.runFor(t, 3*time.Minute, map[time.Duration]func(){
		10 * time.Second: func() { f.wakes.WakeForSeq("Notes", 5) },
	})

	if passes := f.countPasses(); passes != 2 {
		t.Errorf("passes = %d, want the failed one and one after the backoff", passes)
	}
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
		f.work.vaults["v1"] = true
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
				t.Errorf("wait = %v, want the 4 minutes the server named for the second vault", firstWait)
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
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false)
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
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false)
	plan.lastAll = f.clock.Now()
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: []domain.VaultID{"Notes", "Journal"}, Hinted: nil, IsAll: false}}

	plan, err := f.uc.runRound(t.Context(), plan, woken)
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
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false)
	plan.lastAll = f.clock.Now()
	plan = f.uc.reschedule(plan, true)
	retry := plan.next
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: []domain.VaultID{"Notes"}, Hinted: nil, IsAll: false}}

	plan, err := f.uc.runRound(t.Context(), plan, woken)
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
	plan := f.uc.reschedule(schedule{lastAll: f.clock.Now()}, false)
	plan.lastAll = f.clock.Now()
	plan.refusals, plan.sendAt = 3, f.clock.Now().Add(8*time.Minute)
	woken := wake{isTimer: false, pending: ports.PendingWakes{Changed: nil, Hinted: nil, IsAll: true}}

	plan, err := f.uc.runRound(t.Context(), plan, woken)
	if err != nil {
		t.Fatal(err)
	}

	if len(f.pass.Pulls) != 0 || len(f.pass.Calls) != 1 || plan.refusals != 0 {
		t.Errorf("pulls %v, passes %v, refusals %d; want one pass that sends at once, as after a subscription bought again", f.pass.Pulls, f.pass.Calls, plan.refusals)
	}
}

func TestRunSyncEndsBackoffAtOnceWhenASignInSucceeds(t *testing.T) {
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
}

func TestRunSyncIgnoresSignInsWhileNotBackingOff(t *testing.T) {
	f := newRunFixture()
	f.addVault("Notes", 4)
	f.stream.isOpen = true

	f.runFor(t, 5*time.Minute, map[time.Duration]func(){
		10 * time.Second: func() { f.signIns.addSignIn() },
	})

	if passes := f.countPasses(); passes != 1 {
		t.Errorf("passes = %d, want only the pass at start when not backing off", passes)
	}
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
