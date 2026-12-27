package watchchanges_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/relaytest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/watchchanges"
)

const (
	source           domain.VaultID = "Source"
	target           domain.VaultID = "Target"
	retryWait                       = 3 * time.Second
	heartbeat                       = 20 * time.Second
	silenceWait                     = 3 * heartbeat
	longestRetryWait                = 2 * time.Minute
)

type world struct {
	server *synctest.Server
	a, b   *synctest.Computer
	wakes  *wakeLog
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &world{server: server, a: a, b: b, wakes: &wakeLog{mu: sync.Mutex{}, vaults: nil}}
}

type running struct {
	cancel context.CancelFunc
	done   chan struct{}
	err    error
	parks  *atomic.Int32
}

// parkingSignIns counts the waits of the watch for the next sign-in.
type parkingSignIns struct {
	ports.SignIns
	parks *atomic.Int32
}

func (s parkingSignIns) WatchSignIn(count uint64) <-chan struct{} {
	s.parks.Add(1)
	return s.SignIns.WatchSignIn(count)
}

func start(t *testing.T, c *synctest.Computer, hints ports.Hints, waker ports.Waker) *running {
	t.Helper()
	deps := c.WatchDeps(waker)
	deps.Hints = hints
	return startWith(t, deps)
}

func startWith(t *testing.T, deps watchchanges.Deps) *running {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	run := &running{cancel: cancel, done: make(chan struct{}), err: nil, parks: &atomic.Int32{}}
	deps.SignIns = parkingSignIns{SignIns: deps.SignIns, parks: run.parks}
	go func() {
		run.err = watchchanges.NewWatchChanges(deps).Execute(ctx)
		close(run.done)
	}()
	t.Cleanup(func() {
		cancel()
		<-run.done
		if !errors.Is(run.err, context.Canceled) {
			t.Errorf("Execute ended with %v, want context.Canceled", run.err)
		}
	})
	return run
}

func (w *world) streams() int { return w.server.CountStreams() }

func (w *world) countOpenings() int {
	return w.server.CountCalls(syncv1connect.WatchServiceWatchChangesProcedure)
}

func (w *world) awaitStream(t *testing.T) {
	t.Helper()
	synctest.WaitUntil(t, "an open stream", func() bool { return w.streams() == 1 })
}

func (w *world) commitOnA(t *testing.T, text string) {
	t.Helper()
	w.a.WriteNote(source, "Shopping list.md", text)
	if err := w.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
}

func awaitWaitOf(t *testing.T, c *synctest.Clock, want time.Duration) {
	t.Helper()
	for {
		if got := c.AwaitWaitWithin(t, 30*time.Second); got == want {
			return
		}
	}
}

func TestWatchChanges_ACommitOfTheFirstComputerWakesTheVaultOfTheSecond(t *testing.T) {
	w := newWorld(t)
	start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)

	w.commitOnA(t, "milk")

	synctest.WaitUntil(t, "the wake of the vault", func() bool { return w.wakes.Count(target) >= 1 })
}

func TestWatchChanges_WakesOnlyTheVaultsLinkedToTheRemoteVaultOfTheHint(t *testing.T) {
	w := newWorld(t)
	w.b.AddVault(t, "Plain")
	w.a.AddVault(t, "Elsewhere")
	w.a.Connect(t, "Elsewhere")
	w.b.AddVault(t, "Mirror")
	w.b.ConnectExisting(t, "Mirror", w.a.Link(t, "Elsewhere").RemoteVaultID)
	start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)

	w.commitOnA(t, "milk")
	synctest.WaitUntil(t, "the first wake", func() bool { return w.wakes.Count(target) >= 1 })
	w.commitOnA(t, "bread")
	synctest.WaitUntil(t, "the second wake", func() bool { return w.wakes.Count(target) >= 2 })

	if got := w.wakes.Count("Plain") + w.wakes.Count("Mirror"); got != 0 {
		t.Errorf("wakes of a vault without a link or with another remote vault = %d, want none", got)
	}
}

func TestWatchChanges_DoesNotWakeAVaultThatIsAtTheSeqOfTheHint(t *testing.T) {
	w := newWorld(t)
	w.commitOnA(t, "milk")
	if err := w.b.Sync(t.Context(), target); err != nil {
		t.Fatal(err)
	}
	start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)

	w.commitOnA(t, "bread")

	synctest.WaitUntil(t, "the wake for the new seq", func() bool { return w.wakes.Count(target) >= 1 })
	if got := w.wakes.Count(target); got != 1 {
		t.Errorf("wakes = %d, want one for the commit after the pass, none for the seq already pulled", got)
	}
}

func TestWatchChanges_WakesAfterTheReopenForACommitMadeWhileTheStreamWasDown(t *testing.T) {
	w := newWorld(t)
	start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)
	w.server.EndStreams()
	awaitWaitOf(t, w.b.Clock, retryWait)
	if got := w.countOpenings(); got != 1 {
		t.Fatalf("opens before the retry wait ended = %d, want 1", got)
	}
	w.commitOnA(t, "milk")

	w.b.Clock.Advance(retryWait)

	synctest.WaitUntil(t, "the second open", func() bool { return w.countOpenings() == 2 })
	synctest.WaitUntil(t, "the wake of the catch-up", func() bool { return w.wakes.Count(target) >= 1 })
}

func TestWatchChanges_DoublesTheRetryWaitAfterEachFailureOfTheOpenUpToTheLongestWait(t *testing.T) {
	w := newWorld(t)
	w.server.SetDown(true)
	start(t, w.b, w.b.Cloud, w.wakes)

	want := retryWait
	for range 10 {
		if got := w.b.Clock.AwaitWait(t); got != want {
			t.Fatalf("wait = %v, want %v", got, want)
		}
		w.b.Clock.Advance(want)
		want = min(2*want, longestRetryWait)
	}
}

func TestWatchChanges_WaitsTheShortRetryWaitAgainOnceTheStreamStayedOpen(t *testing.T) {
	w := newWorld(t)
	w.server.SetDown(true)
	start(t, w.b, w.b.Cloud, w.wakes)
	for _, want := range []time.Duration{retryWait, 2 * retryWait} {
		awaitWaitOf(t, w.b.Clock, want)
		w.b.Clock.Advance(want)
	}
	awaitWaitOf(t, w.b.Clock, 4*retryWait)
	w.server.SetDown(false)
	w.b.Clock.Advance(4 * retryWait)
	w.awaitStream(t)
	awaitWaitOf(t, w.b.Clock, silenceWait)

	w.b.Clock.Advance(longestRetryWait)

	awaitWaitOf(t, w.b.Clock, retryWait)
}

func TestWatchChanges_RaisesNoHealthItemWhileTheStreamFails(t *testing.T) {
	w := newWorld(t)
	w.server.SetDown(true)
	start(t, w.b, w.b.Cloud, w.wakes)

	for range 3 {
		w.b.Clock.Advance(w.b.Clock.AwaitWait(t))
	}

	if items := w.b.Health.List(); len(items) != 0 {
		t.Errorf("health items = %v, want none", items)
	}
}

func TestWatchChanges_ReopensTheStreamAfterAThreeHeartbeatsOfSilence(t *testing.T) {
	w := newWorld(t)
	relay := relaytest.NewRelay(t, w.server.URL)
	start(t, w.b, w.b.NewCloud(relay.URL, w.b.SignIn), w.wakes)
	synctest.WaitUntil(t, "the stream through the relay", func() bool { return relay.CountConns() == 1 })
	awaitWaitOf(t, w.b.Clock, silenceWait)
	relay.Pause()

	synctest.WaitUntil(t, "the second open", func() bool {
		w.b.Clock.Advance(silenceWait)
		return relay.CountConns() == 2
	})
}

func TestWatchChanges_ARealHeartbeatStartsTheSilenceWaitAgain(t *testing.T) {
	w := newWorld(t)
	start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)
	awaitWaitOf(t, w.b.Clock, silenceWait)
	w.b.Clock.Advance(4 * time.Second)
	awaitWaitOf(t, w.b.Clock, silenceWait)

	w.b.Clock.Advance(4 * time.Second)

	awaitWaitOf(t, w.b.Clock, silenceWait)
	if got := w.countOpenings(); got != 1 {
		t.Errorf("opens = %d, want the one stream kept after a heartbeat", got)
	}
}

func TestWatchChanges_SignsInOnceAndOpensAgainWhenTheOpenIsRefusedForWantOfASession(t *testing.T) {
	w := newWorld(t)
	var refreshes atomic.Int32
	hints := w.b.NewCloud(w.server.URL, func(ctx context.Context) error {
		refreshes.Add(1)
		return w.b.SignIn(ctx)
	})
	w.server.EndSessions()

	start(t, w.b, hints, w.wakes)

	// The server counts the refused open as a stream until it answers, so the test waits for the sign-in too.
	synctest.WaitUntil(t, "a stream opened after the sign-in", func() bool { return refreshes.Load() > 0 && w.streams() == 1 })
	if got := refreshes.Load(); got != 1 {
		t.Errorf("sign-ins = %d, want 1", got)
	}
}

func TestWatchChanges_OpensNoMoreWhenTheSecondOpenIsRefusedTooAndOpensAgainAfterTheNextSignIn(t *testing.T) {
	w := newWorld(t)
	var refreshes atomic.Int32
	hints := w.b.NewCloud(w.server.URL, func(context.Context) error {
		refreshes.Add(1)
		return nil
	})
	w.server.EndSessions()
	run := start(t, w.b, hints, w.wakes)
	synctest.WaitUntil(t, "the second refused open", func() bool { return w.countOpenings() == 2 })

	w.expectOpenings(t, run, 2)

	if err := w.b.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.awaitStream(t)
	if got := refreshes.Load(); got != 1 {
		t.Errorf("sign-ins of the stream = %d, want 1", got)
	}
}

func TestWatchChanges_ReturnsAndClosesTheStreamWhenItsContextEnds(t *testing.T) {
	w := newWorld(t)
	run := start(t, w.b, w.b.Cloud, w.wakes)
	w.awaitStream(t)

	run.cancel()

	<-run.done
	if run.err != nil && !errors.Is(run.err, context.Canceled) {
		t.Errorf("error = %v, want none or the error of the context", run.err)
	}
	synctest.WaitUntil(t, "no open stream", func() bool { return w.streams() == 0 })
}

func TestWatchChanges_WaitsBetweenHalfAndTheFullRetryWaitSoThatDevicesDoNotReconnectTogether(t *testing.T) {
	w := newWorld(t)
	w.server.SetDown(true)
	deps := w.b.WatchDeps(w.wakes)
	deps.Jitter = synctest.NewJitter(0, 0.5, 1)
	startWith(t, deps)

	base := retryWait
	for i, fraction := range []float64{0, 0.5, 1} {
		wantWait := base/2 + time.Duration(float64(base/2)*fraction)
		got := w.b.Clock.AwaitWait(t)
		if got != wantWait {
			t.Fatalf("wait %d = %v, want %v: half of %v plus %v of its other half", i, got, wantWait, base, fraction)
		}
		w.b.Clock.Advance(got)
		base = min(2*base, longestRetryWait)
	}
}

func TestWatchChanges_SpreadsTheWaitOfManyDevicesOverTheRetryWait(t *testing.T) {
	w := newWorld(t)
	w.server.SetDown(true)
	seen := map[time.Duration]bool{}
	for device := range 5 {
		deps := w.b.WatchDeps(w.wakes)
		deps.Jitter = synctest.NewJitter(float64(device) / 4)
		run := startWith(t, deps)
		seen[w.b.Clock.AwaitWait(t)] = true
		run.cancel()
		<-run.done
	}

	if len(seen) != 5 {
		t.Errorf("%d different first waits for 5 devices, want 5: %v", len(seen), seen)
	}
	for got := range seen {
		if got < retryWait/2 || got > retryWait {
			t.Errorf("wait = %v, want within %v and %v", got, retryWait/2, retryWait)
		}
	}
}

func (w *world) expectNoReopen(t *testing.T, run *running) {
	t.Helper()
	w.expectOpenings(t, run, 1)
}

func (w *world) expectOpenings(t *testing.T, run *running, want int) {
	t.Helper()
	// One attempt makes every refused open, the one after its own sign-in included, before the watch waits for the next sign-in.
	synctest.WaitUntil(t, "the wait for the next sign-in", func() bool { return run.parks.Load() > 0 })
	if got := w.countOpenings(); got != want {
		t.Fatalf("opens = %d, want %d: the refused opens and no retry before the next sign-in", got, want)
	}
}

func TestWatchChanges_OpensNoMoreWhileTheServerNeedsAnotherVersionAndOpensAgainAfterTheNextSignIn(t *testing.T) {
	w := newWorld(t)
	w.server.SetProtocol(accountprotocol.Version + 1)
	run := start(t, w.b, w.b.Cloud, w.wakes)
	synctest.WaitUntil(t, "the refused open", func() bool { return w.countOpenings() == 1 })

	w.expectNoReopen(t, run)

	w.server.SetProtocol(accountprotocol.Version)
	if err := w.b.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.awaitStream(t)
}

func TestWatchChanges_OpensNoMoreWhenTheSignInFindsTheDeviceRevokedOrNoIdentity(t *testing.T) {
	for name, refusal := range map[string]error{
		"revoked":     sessiondomain.DeviceRevokedError{Chain: []byte("chain")},
		"no identity": sessiondomain.ErrNoIdentity,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			hints := w.b.NewCloud(w.server.URL, func(context.Context) error { return refusal })
			w.server.EndSessions()
			run := start(t, w.b, hints, w.wakes)
			synctest.WaitUntil(t, "the refused open", func() bool { return w.countOpenings() == 1 })

			w.expectNoReopen(t, run)

			if err := w.b.SignIn(t.Context()); err != nil {
				t.Fatal(err)
			}
			w.awaitStream(t)
		})
	}
}

type wakeLog struct {
	mu     sync.Mutex
	vaults []domain.VaultID
}

func (w *wakeLog) WakeAll() {}

func (w *wakeLog) WakeAllNow() {}

func (w *wakeLog) WakeForSeq(vault domain.VaultID, _ uint64) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.vaults = append(w.vaults, vault)
}

func (w *wakeLog) Count(vault domain.VaultID) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(slices.DeleteFunc(slices.Clone(w.vaults), func(one domain.VaultID) bool { return one != vault }))
}
