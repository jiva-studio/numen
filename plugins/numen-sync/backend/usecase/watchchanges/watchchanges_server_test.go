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
	"github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1/syncv1connect"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/watchchanges"
)

const (
	source    domain.VaultID = "Source"
	target    domain.VaultID = "Target"
	retryWait                = 3 * time.Second
)

type world struct {
	server *stacktest.Server
	a, b   *synctest.Computer
	wakes  *wakeLog
}

func newWorld(t *testing.T) *world {
	t.Helper()
	clock := stacktest.NewClock(stacktest.GetStart())
	server := stacktest.NewServer(t, clock)
	words := stacktest.NewWords(t)
	a := synctest.NewFirstComputer(t, server, clock, string(source), words)
	a.Connect(t, source)
	b := synctest.NewSecondComputer(t, server, clock, string(target), words, a)
	b.ConnectExisting(t, target, a.Link(t, source).RemoteVaultID)
	return &world{server: server, a: a, b: b, wakes: &wakeLog{mu: sync.Mutex{}, vaults: nil}}
}

func start(t *testing.T, c *synctest.Computer, hints ports.Hints, waker ports.Waker) {
	t.Helper()
	deps := c.WatchDeps(waker)
	deps.Hints = hints
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() { ended <- watchchanges.NewWatchChanges(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute ended with %v, want context.Canceled", err)
		}
	})
}

func (w *world) streams() int { return w.server.CountStreams() }

func (w *world) countOpenings() int {
	return w.server.CountCalls(syncv1connect.WatchServiceWatchChangesProcedure)
}

func (w *world) awaitStream(t *testing.T) {
	t.Helper()
	stacktest.WaitUntil(t, "an open stream", func() bool { return w.streams() == 1 })
}

func (w *world) commitOnA(t *testing.T, text string) {
	t.Helper()
	w.a.WriteNote(source, "Shopping list.md", text)
	if err := w.a.Sync(t.Context(), source); err != nil {
		t.Fatal(err)
	}
}

func awaitWaitOf(t *testing.T, c *stacktest.Clock, want time.Duration) {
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

	stacktest.WaitUntil(t, "the wake of the vault", func() bool { return w.wakes.Count(target) >= 1 })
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

	stacktest.WaitUntil(t, "the second open", func() bool { return w.countOpenings() == 2 })
	stacktest.WaitUntil(t, "the wake of the catch-up", func() bool { return w.wakes.Count(target) >= 1 })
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
	stacktest.WaitUntil(t, "a stream opened after the sign-in", func() bool { return refreshes.Load() > 0 && w.streams() == 1 })
	if got := refreshes.Load(); got != 1 {
		t.Errorf("sign-ins = %d, want 1", got)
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
