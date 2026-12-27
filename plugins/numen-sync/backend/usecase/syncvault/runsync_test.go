package syncvault_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
)

const interval = 30 * time.Second

func startRun(t *testing.T, c *synctest.Computer, wakes syncvault.Wakes) {
	t.Helper()
	startRunOver(t, c.RunDeps(interval, wakes))
}

func startRunOver(t *testing.T, deps syncvault.RunDeps) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- syncvault.NewRunSync(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("RunSync ended with %v, want the error of its context", err)
		}
	})
}

func hasHeadOf(t *testing.T, c *synctest.Computer, text string) func() bool {
	t.Helper()
	return func() bool {
		heads := c.ReadChanges(t, c.GetRemoteID(t, source))
		if len(heads) != 1 {
			return false
		}
		plain, isFound := c.FindBlob(t, c.GetKeyOf(t, source, heads[0].GetRevision()), heads[0].GetRevision())
		return isFound && string(plain) == text
	}
}

func TestRunSync_RunsAPassOverEveryConnectedVaultAtStart(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())

	synctest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
}

func TestRunSync_RunsAPassAfterEachInterval(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	startRun(t, p.a, p.a.NewWakes())
	synctest.WaitUntil(t, "the first pass", hasHeadOf(t, p.a, "milk"))
	if waited := p.a.Clock.AwaitWait(t); waited != interval {
		t.Fatalf("wait = %v, want the interval of %v", waited, interval)
	}
	p.a.WriteNote(source, "Shopping list.md", "bread")

	p.a.Clock.Advance(interval)

	synctest.WaitUntil(t, "the second pass", hasHeadOf(t, p.a, "bread"))
}

func TestRunSync_RunsAPassAtOnceWhenFilesOfAConnectedVaultChange(t *testing.T) {
	p := newPair(t)
	wakes := p.a.NewWakes()
	startRun(t, p.a, wakes)
	p.a.Clock.AwaitWait(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")

	wakes.Wake(source)

	synctest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
}

func TestRunSync_BacksOffWhileTheServerIsAwayAndWaitsTheIntervalAgainAfterASuccess(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	p.server.SetDown(true)
	startRun(t, p.a, p.a.NewWakes())
	synctest.WaitUntil(t, "the warning", func() bool { return p.a.HasItem("Could not reach the sync server") })
	first := p.a.Clock.AwaitWait(t)
	p.a.Clock.Advance(first)
	second := p.a.Clock.AwaitWait(t)

	p.server.SetDown(false)
	p.a.Clock.Advance(second)

	synctest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
	synctest.WaitUntil(t, "the warning cleared", func() bool { return !p.a.HasItemKey("server-unreachable") })
	third := p.a.Clock.AwaitWait(t)
	if first != 2*interval || second != 4*interval || third != interval {
		t.Errorf("waits = %v, %v, then %v, want %v and %v after the failed passes and %v after the success", first, second, third, 2*interval, 4*interval, interval)
	}
}

func TestRunSync_PassesOverNoVaultThatIsNotConnected(t *testing.T) {
	p := newPair(t)
	p.a.AddVault(t, "Plain")
	p.a.WriteNote("Plain", "Private.md", "tea")
	p.a.WriteNote(source, "Shopping list.md", "milk")

	startRun(t, p.a, p.a.NewWakes())

	synctest.WaitUntil(t, "the note on the server", hasHeadOf(t, p.a, "milk"))
	if p.a.HasItemKey("server-unreachable") {
		t.Errorf("health items = %+v, want none for a vault that is not connected", p.a.Health.List())
	}
	if _, err := p.a.Host.Store("Plain").Read(t.Context(), synctest.LinkFile); err == nil {
		t.Error("link.json exists in a vault that was never connected")
	}
}

func TestRunSync_AChangedVaultDoesNotDelayThePassOverEveryVault(t *testing.T) {
	p := newPair(t)
	wakes := p.a.NewWakes()
	startRun(t, p.a, wakes)
	p.a.Clock.AwaitWait(t)
	p.a.Clock.Advance(10 * time.Second)

	wakes.Wake(source)

	if waited := p.a.Clock.AwaitWait(t); waited != interval-10*time.Second {
		t.Errorf("wait = %v, want the %v that are left of the interval", waited, interval-10*time.Second)
	}
}

type flakyPass struct {
	round.Pass
	err atomic.Pointer[error]
}

func (p *flakyPass) Execute(ctx context.Context, id domain.VaultID) error {
	if failure := p.err.Load(); failure != nil {
		return *failure
	}
	return p.Pass.Execute(ctx, id)
}

func findItem(c *synctest.Computer, key string) (health.Item, bool) {
	for _, item := range c.Health.List() {
		if item.Key == key {
			return item, true
		}
	}
	return health.Item{}, false
}

func TestRunSync_NamesTheVaultAndTheReasonOfAFailedPassAndClearsThemOnSuccess(t *testing.T) {
	p := newPair(t)
	rounds := p.a.RoundDeps()
	failing := &flakyPass{Pass: rounds.Pass}
	var missing error = vaultlink.FolderMissingError{Name: string(source), Path: "/notes/gone"}
	failing.err.Store(&missing)
	rounds.Pass = failing
	var logged atomic.Int32
	rounds.Report = func(_ context.Context, id domain.VaultID, _ error) {
		if id == source {
			logged.Add(1)
		}
	}
	deps := p.a.RunDeps(interval, p.a.NewWakes())
	deps.Round = round.NewRound(rounds)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- syncvault.NewRunSync(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})

	synctest.WaitUntil(t, "the item of the failed vault", func() bool { return p.a.HasItem("Could not sync the vault «" + string(source) + "»") })

	item, _ := findItem(p.a, "sync-failed")
	if !strings.Contains(item.Detail, "is missing: /notes/gone") {
		t.Errorf("detail = %q, want the plain reason", item.Detail)
	}
	if logged.Load() == 0 {
		t.Error("the failure of the pass was not reported to the log")
	}
	failing.err.Store(nil)
	p.a.Clock.Advance(p.a.Clock.AwaitWait(t))
	synctest.WaitUntil(t, "the item cleared", func() bool { return !p.a.HasItemKey("sync-failed") })
}

// timedPass is a pass that fails while err is set and sends the time of the clock at each start.
type timedPass struct {
	flakyPass
	clock  *synctest.Clock
	starts chan time.Time
}

func (p *timedPass) Execute(ctx context.Context, id domain.VaultID) error {
	p.starts <- p.clock.Now()
	return p.flakyPass.Execute(ctx, id)
}

func (p *timedPass) takeStart(t *testing.T) time.Time {
	t.Helper()
	select {
	case at := <-p.starts:
		return at
	case <-time.After(5 * time.Second):
		t.Fatal("no pass started")
		return time.Time{}
	}
}

func startFailingRun(t *testing.T, p *pair, wakes syncvault.Wakes) *timedPass {
	t.Helper()
	rounds := p.a.RoundDeps()
	failing := &timedPass{flakyPass: flakyPass{Pass: rounds.Pass}, clock: p.a.Clock, starts: make(chan time.Time, 16)}
	unreachable := sessiondomain.ErrUnreachable
	failing.err.Store(&unreachable)
	rounds.Pass = failing
	deps := p.a.RunDeps(interval, wakes)
	deps.Round = round.NewRound(rounds)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- syncvault.NewRunSync(deps).Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil && !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
	})
	return failing
}

func TestRunSync_PassesOnAHintOfTheServerOnlyAfterTheBackoffOfAFailedPass(t *testing.T) {
	p := newPair(t)
	wakes := p.a.NewWakes()
	failing := startFailingRun(t, p, wakes)
	start := p.a.Clock.Now()
	backoff := p.a.Clock.AwaitWait(t)
	wakes.WakeForSeq(source, 1<<62)

	failing.err.Store(nil)
	p.a.Clock.Advance(backoff)

	failing.takeStart(t)
	if at := failing.takeStart(t); !at.Equal(start.Add(backoff)) {
		t.Errorf("pass 2 started %v after the failed one, want %v: a hint does not end the backoff", at.Sub(start), backoff)
	}
	p.a.Clock.AwaitWait(t)
	select {
	case at := <-failing.starts:
		t.Errorf("a third pass started %v after the failed one, want the pass after the backoff to cover the hint", at.Sub(start))
	default:
	}
}

func TestRunSync_AChangeOfFilesEndsTheBackoffOfAFailedPass(t *testing.T) {
	p := newPair(t)
	p.a.WriteNote(source, "Shopping list.md", "milk")
	wakes := p.a.NewWakes()
	failing := startFailingRun(t, p, wakes)
	if backoff := p.a.Clock.AwaitWait(t); backoff != 2*interval {
		t.Fatalf("wait after the failed pass = %v, want %v", backoff, 2*interval)
	}

	failing.err.Store(nil)
	wakes.Wake(source)

	if waited := p.a.Clock.AwaitWait(t); waited != interval {
		t.Errorf("wait after the pass of the change = %v, want the interval of %v", waited, interval)
	}
	if first, second := failing.takeStart(t), failing.takeStart(t); !second.Equal(first) {
		t.Errorf("passes started at %v and %v, want the second at once on the change", first, second)
	}
}
