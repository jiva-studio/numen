package syncvault

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type runFakePass struct {
	mu    sync.Mutex
	calls []domain.VaultID
	fn    func(ctx context.Context, id domain.VaultID) error
}

func (f *runFakePass) Execute(ctx context.Context, id domain.VaultID) error {
	f.mu.Lock()
	f.calls = append(f.calls, id)
	fn := f.fn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, id)
	}
	return nil
}

func (f *runFakePass) Pull(ctx context.Context, id domain.VaultID) error { return f.Execute(ctx, id) }

type runFakeHost struct {
	vaults []domain.Vault
	err    error
	calls  int
}

func (f *runFakeHost) GetVaults(_ context.Context) ([]domain.Vault, error) {
	f.calls++
	if f.err != nil {
		return nil, f.err
	}
	return append([]domain.Vault(nil), f.vaults...), nil
}

func (f *runFakeHost) GetFiles(domain.VaultID) ports.Files         { return nil }
func (f *runFakeHost) GetAbsent(domain.VaultID) ports.Absent       { return nil }
func (f *runFakeHost) GetTransfers(domain.VaultID) ports.Transfers { return nil }
func (f *runFakeHost) Store(domain.VaultID) ports.Store            { return nil }

type runFakeLinks struct {
	links map[domain.VaultID]vaultlink.Link
	errs  map[domain.VaultID]error
}

func newRunFakeLinks() *runFakeLinks {
	return &runFakeLinks{
		links: map[domain.VaultID]vaultlink.Link{},
		errs:  map[domain.VaultID]error{},
	}
}

func (f *runFakeLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, isSet := f.errs[id]; isSet {
		return vaultlink.Link{}, err
	}
	link, isFound := f.links[id]
	if !isFound {
		return vaultlink.Link{}, vaultlink.ErrNotConnected
	}
	return link, nil
}

func (f *runFakeLinks) WriteLink(_ context.Context, id domain.VaultID, link vaultlink.Link) error {
	f.links[id] = link
	return nil
}

func (f *runFakeLinks) UpdateLink(_ context.Context, _ domain.VaultID, _ func(*vaultlink.Link) error) error {
	return nil
}

type runFakeHealth struct {
	reported  []health.Item
	cleared   []string
	reportErr error
	clearErrs map[string]error
}

func newRunFakeHealth() *runFakeHealth {
	return &runFakeHealth{clearErrs: map[string]error{}}
}

func (f *runFakeHealth) Report(_ context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	return f.reportErr
}

func (f *runFakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErrs[key]
}

type runFakeClock struct {
	mu     sync.Mutex
	now    time.Time
	waits  []time.Duration
	waitFn func(ctx context.Context, d time.Duration) error
}

func (f *runFakeClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *runFakeClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func (f *runFakeClock) Wait(ctx context.Context, d time.Duration) error {
	f.mu.Lock()
	f.waits = append(f.waits, d)
	fn := f.waitFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, d)
	}
	<-ctx.Done()
	return ctx.Err()
}

type runFakeJitter struct {
	limits []time.Duration
	pickFn func(limit time.Duration) time.Duration
}

func (f *runFakeJitter) Pick(limit time.Duration) time.Duration {
	f.limits = append(f.limits, limit)
	if f.pickFn != nil {
		return f.pickFn(limit)
	}
	return 0
}

type runFakeWarner struct {
	calls int
	err   error
}

func (f *runFakeWarner) Execute(_ context.Context) error {
	f.calls++
	return f.err
}

type runReport struct {
	vault domain.VaultID
	err   error
}

type runFixture struct {
	pass     *runFakePass
	host     *runFakeHost
	links    *runFakeLinks
	health   *runFakeHealth
	clock    *runFakeClock
	jitter   *runFakeJitter
	warn     *runFakeWarner
	interval time.Duration
	changed  chan domain.VaultID
	hinted   chan domain.VaultID
	reports  []runReport
	uc       *RunSync
}

func newRunFixture() *runFixture {
	f := &runFixture{
		pass:     &runFakePass{},
		host:     &runFakeHost{},
		links:    newRunFakeLinks(),
		health:   newRunFakeHealth(),
		clock:    &runFakeClock{now: time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)},
		jitter:   &runFakeJitter{},
		warn:     &runFakeWarner{},
		interval: time.Minute,
		changed:  make(chan domain.VaultID, 4),
		hinted:   make(chan domain.VaultID, 4),
	}
	f.uc = NewRunSync(RunDeps{
		Pass:     f.pass,
		Host:     f.host,
		State:    f.links,
		Health:   f.health,
		Clock:    f.clock,
		Jitter:   f.jitter,
		Warn:     f.warn,
		Interval: func() time.Duration { return f.interval },
		Changed:  f.changed,
		Hinted:   f.hinted,
		Describe: func(err error) string { return "desc:" + err.Error() },
		Report: func(_ context.Context, vault domain.VaultID, err error) {
			f.reports = append(f.reports, runReport{vault: vault, err: err})
		},
	})
	return f
}

func TestTruncate(t *testing.T) {
	if got := truncate("hello", 5); got != "hello" {
		t.Fatalf("truncate equal = %q, want hello", got)
	}
	if got := truncate("hello", 10); got != "hello" {
		t.Fatalf("truncate shorter = %q, want hello", got)
	}
	if got := truncate("приветмир", 6); got != "привет" {
		t.Fatalf("truncate multibyte = %q, want привет", got)
	}
}

func TestRunSyncGetBackoffAndReschedule(t *testing.T) {
	f := newRunFixture()
	f.interval = time.Minute
	f.jitter.pickFn = func(limit time.Duration) time.Duration { return limit / 2 }

	// failures=1 -> limit=2m -> base 1m + jitter(1m)=30s = 1m30s
	if got := f.uc.getBackoff(1); got != 90*time.Second {
		t.Fatalf("getBackoff(1) = %v, want 1m30s", got)
	}
	// failures=2 -> limit=4m -> base 2m + jitter(2m)=1m = 3m
	if got := f.uc.getBackoff(2); got != 3*time.Minute {
		t.Fatalf("getBackoff(2) = %v, want 3m", got)
	}
	// failures=6 -> clamped to MaxBackoff(30m) -> base 15m + jitter(15m)=7m30s = 22m30s
	if got := f.uc.getBackoff(6); got != 22*time.Minute+30*time.Second {
		t.Fatalf("getBackoff(6) = %v, want 22m30s", got)
	}

	// interval > MaxBackoff -> ceiling is interval
	f.interval = 40 * time.Minute
	f.jitter.pickFn = func(_ time.Duration) time.Duration { return 0 }
	if got := f.uc.getBackoff(3); got != 20*time.Minute {
		t.Fatalf("getBackoff with large interval = %v, want 20m", got)
	}

	// reschedule success resets failures to 0
	f.interval = 5 * time.Minute
	okPlan := f.uc.reschedule(schedule{failures: 3}, false)
	if okPlan.failures != 0 || !okPlan.next.Equal(f.clock.Now().Add(5*time.Minute)) {
		t.Fatalf("reschedule(false) = %+v", okPlan)
	}

	// reschedule failure increments failures
	failPlan := f.uc.reschedule(okPlan, true)
	if failPlan.failures != 1 || !failPlan.next.Equal(f.clock.Now().Add(5*time.Minute)) {
		t.Fatalf("reschedule(true) = %+v", failPlan)
	}
}

func TestRunSyncPass(t *testing.T) {
	t.Run("not connected link skips Pass.Execute", func(t *testing.T) {
		f := newRunFixture()
		isConn, err := f.uc.pass(t.Context(), "v1")
		if isConn || err != nil {
			t.Fatalf("pass() = (%v, %v), want (false, nil)", isConn, err)
		}
		if len(f.pass.calls) != 0 {
			t.Fatalf("Pass.Execute should not be called")
		}
	})

	t.Run("received share success returns not connected", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		isConn, err := f.uc.pass(t.Context(), "v1")
		if isConn || err != nil {
			t.Fatalf("pass() = (%v, %v), want (false, nil)", isConn, err)
		}
		if len(f.pass.calls) != 1 {
			t.Fatalf("Pass.Execute calls = %d, want 1", len(f.pass.calls))
		}
	})

	t.Run("received share ErrEnded is suppressed", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.fn = func(context.Context, domain.VaultID) error { return share.ErrEnded }
		isConn, err := f.uc.pass(t.Context(), "v1")
		if isConn || err != nil {
			t.Fatalf("pass() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("received share other error is returned with isConnected false", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		wantErr := errors.New("share fail")
		f.pass.fn = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, err := f.uc.pass(t.Context(), "v1")
		if isConn || !errors.Is(err, wantErr) {
			t.Fatalf("pass() = (%v, %v), want (false, %v)", isConn, err, wantErr)
		}
	})

	t.Run("synced vault ErrNotConnected from Pass returns false nil", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.fn = func(context.Context, domain.VaultID) error { return vaultlink.ErrNotConnected }
		isConn, err := f.uc.pass(t.Context(), "v1")
		if isConn || err != nil {
			t.Fatalf("pass() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("synced vault success returns true nil", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		isConn, err := f.uc.pass(t.Context(), "v1")
		if !isConn || err != nil {
			t.Fatalf("pass() = (%v, %v), want (true, nil)", isConn, err)
		}
	})

	t.Run("synced vault error returns true err", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		wantErr := errors.New("sync boom")
		f.pass.fn = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, err := f.uc.pass(t.Context(), "v1")
		if !isConn || !errors.Is(err, wantErr) {
			t.Fatalf("pass() = (%v, %v), want (true, %v)", isConn, err, wantErr)
		}
	})
}

func TestRunSyncPickAndFinish(t *testing.T) {
	t.Run("pick reports all failures and prefers first unreachable", func(t *testing.T) {
		f := newRunFixture()
		err1 := errors.New("disk error")
		err2 := sessiondomain.ErrUnreachable
		err3 := sessiondomain.ErrUnreachable
		picked := f.uc.pick(t.Context(), []failure{
			{vault: domain.Vault{ID: "v1", Name: "One"}, err: err1},
			{vault: domain.Vault{ID: "v2", Name: "Two"}, err: err2},
			{vault: domain.Vault{ID: "v3", Name: "Three"}, err: err3},
		})
		if len(f.reports) != 3 {
			t.Fatalf("len(reports) = %d, want 3", len(f.reports))
		}
		if picked == nil || picked.vault.ID != "v2" {
			t.Fatalf("picked = %+v, want v2", picked)
		}
	})

	t.Run("finish stops early when context canceled", func(t *testing.T) {
		f := newRunFixture()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		isFailed, err := f.uc.finish(ctx, nil, true)
		if isFailed || !errors.Is(err, context.Canceled) {
			t.Fatalf("finish() = (%v, %v), want (false, context.Canceled)", isFailed, err)
		}
		if f.warn.calls != 0 || len(f.health.cleared) != 0 || len(f.health.reported) != 0 {
			t.Fatalf("finish should not call warn or health when canceled")
		}
	})

	t.Run("finish clears health when no connected vault without calling Warn", func(t *testing.T) {
		f := newRunFixture()
		isFailed, err := f.uc.finish(t.Context(), nil, false)
		if isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (false, nil)", isFailed, err)
		}
		if f.warn.calls != 0 {
			t.Fatalf("warn.calls = %d, want 0", f.warn.calls)
		}
		if len(f.health.cleared) != 2 || f.health.cleared[0] != keyUnreachable || f.health.cleared[1] != keyFailed {
			t.Fatalf("cleared = %v, want [%s %s]", f.health.cleared, keyUnreachable, keyFailed)
		}
	})

	t.Run("finish runs Warn when connected and reports Warn failure", func(t *testing.T) {
		f := newRunFixture()
		wantErr := errors.New("sub check failed")
		f.warn.err = wantErr
		isFailed, err := f.uc.finish(t.Context(), nil, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if f.warn.calls != 1 {
			t.Fatalf("warn.calls = %d, want 1", f.warn.calls)
		}
		if len(f.reports) != 1 || f.reports[0].vault != "" || !errors.Is(f.reports[0].err, wantErr) {
			t.Fatalf("reports = %+v", f.reports)
		}
		if len(f.health.reported) != 1 || f.health.reported[0].Key != keyFailed || f.health.reported[0].Text != textFailed {
			t.Fatalf("reported = %+v", f.health.reported)
		}
	})

	t.Run("finish raises unreachable warning", func(t *testing.T) {
		f := newRunFixture()
		isFailed, err := f.uc.finish(t.Context(), &failure{vault: domain.Vault{ID: "v1", Name: "Notes"}, err: sessiondomain.ErrUnreachable}, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.reported) != 1 {
			t.Fatalf("len(reported) = %d, want 1", len(f.health.reported))
		}
		item := f.health.reported[0]
		if item.Key != keyUnreachable || item.Detail != "" || item.Severity != health.Warning {
			t.Fatalf("item = %+v", item)
		}
	})

	t.Run("finish formats vault name and truncates name and detail", func(t *testing.T) {
		f := newRunFixture()
		longName := strings.Repeat("a", maxName+15)
		longErr := errors.New(strings.Repeat("e", maxDetail+25))
		isFailed, err := f.uc.finish(t.Context(), &failure{vault: domain.Vault{ID: "v1", Name: longName}, err: longErr}, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
		}
		item := f.health.reported[0]
		wantText := "Could not sync the vault «" + strings.Repeat("a", maxName) + "»"
		if item.Key != keyFailed || item.Text != wantText || len([]rune(item.Detail)) != maxDetail || item.Severity != health.Warning {
			t.Fatalf("item = %+v (detail runes=%d)", item, len([]rune(item.Detail)))
		}
	})

	t.Run("clear returns first error and stops", func(t *testing.T) {
		f := newRunFixture()
		wantErr := errors.New("clear failed")
		f.health.clearErrs[keyUnreachable] = wantErr
		if err := f.uc.clear(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("clear() err = %v, want %v", err, wantErr)
		}
		if len(f.health.cleared) != 1 {
			t.Fatalf("cleared = %v, want only first key", f.health.cleared)
		}
	})
}

func TestRunSyncPassAllAndPassOne(t *testing.T) {
	t.Run("passAll handles GetVaults error", func(t *testing.T) {
		f := newRunFixture()
		f.host.err = errors.New("host down")
		isFailed, err := f.uc.passAll(t.Context())
		if !isFailed || err != nil {
			t.Fatalf("passAll() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.reported) != 1 || f.health.reported[0].Text != textFailed {
			t.Fatalf("reported = %+v", f.health.reported)
		}
	})

	t.Run("passOne resolves vault name on error", func(t *testing.T) {
		f := newRunFixture()
		f.host.vaults = []domain.Vault{{ID: "v1", Name: "Journal"}}
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.fn = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		isFailed, err := f.uc.passOne(t.Context(), "v1")
		if !isFailed || err != nil {
			t.Fatalf("passOne() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.reported) != 1 || !strings.Contains(f.health.reported[0].Text, "Journal") {
			t.Fatalf("reported = %+v, want Journal in text", f.health.reported)
		}
	})

	t.Run("passOne falls back to generic text when GetVaults fails or vault missing", func(t *testing.T) {
		f := newRunFixture()
		f.host.err = errors.New("no host")
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.fn = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		isFailed, err := f.uc.passOne(t.Context(), "v1")
		if !isFailed || err != nil {
			t.Fatalf("passOne() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.reported) != 1 || f.health.reported[0].Text != textFailed {
			t.Fatalf("reported = %+v, want %q", f.health.reported, textFailed)
		}
	})

	t.Run("passOne success does not list vaults", func(t *testing.T) {
		f := newRunFixture()
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}

		isFailed, err := f.uc.passOne(t.Context(), "v1")
		if isFailed || err != nil {
			t.Fatalf("passOne() = (%v, %v), want (false, nil)", isFailed, err)
		}
		if f.host.calls != 0 {
			t.Fatalf("GetVaults calls = %d, want 0", f.host.calls)
		}
	})
}

func TestRunSyncWait(t *testing.T) {
	t.Run("clamps negative wait to zero and returns wakeTimer", func(t *testing.T) {
		f := newRunFixture()
		f.clock.waitFn = func(_ context.Context, _ time.Duration) error { return nil }

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(-time.Minute), false)
		if id != "" || kind != wakeTimer || err != nil {
			t.Fatalf("wait() = (%q, %v, %v), want (\"\", wakeTimer, nil)", id, kind, err)
		}
		if len(f.clock.waits) != 1 || f.clock.waits[0] != 0 {
			t.Fatalf("waits = %v, want [0]", f.clock.waits)
		}
	})

	t.Run("wakes on Changed and ignores non-canceled clock wait error check", func(t *testing.T) {
		f := newRunFixture()
		f.changed <- "v1"

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(time.Minute), false)
		if id != "v1" || kind != wakeChange || err != nil {
			t.Fatalf("wait() = (%q, %v, %v), want (v1, wakeChange, nil)", id, kind, err)
		}
	})

	t.Run("returns clock error when Changed cancels wait and clock returns non-canceled error", func(t *testing.T) {
		f := newRunFixture()
		clockErr := errors.New("clock broken")
		f.clock.waitFn = func(ctx context.Context, _ time.Duration) error {
			<-ctx.Done()
			return clockErr
		}
		f.changed <- "v1"

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(time.Minute), false)
		if id != "" || kind != wakeChange || !errors.Is(err, clockErr) {
			t.Fatalf("wait() = (%q, %v, %v), want (\"\", wakeChange, %v)", id, kind, err, clockErr)
		}
	})

	t.Run("wakes on Hinted when not backing off", func(t *testing.T) {
		f := newRunFixture()
		f.hinted <- "v2"

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(time.Minute), false)
		if id != "v2" || kind != wakeHint || err != nil {
			t.Fatalf("wait() = (%q, %v, %v), want (v2, wakeHint, nil)", id, kind, err)
		}
	})

	t.Run("ignores Hinted when backing off", func(t *testing.T) {
		f := newRunFixture()
		f.hinted <- "v2"
		f.clock.waitFn = func(_ context.Context, _ time.Duration) error { return nil }

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(time.Minute), true)
		if id != "" || kind != wakeTimer || err != nil {
			t.Fatalf("wait() = (%q, %v, %v), want (\"\", wakeTimer, nil)", id, kind, err)
		}
	})
}

func TestRunSyncExecuteLoop(t *testing.T) {
	t.Run("returns non-context error from initial passAll", func(t *testing.T) {
		f := newRunFixture()
		wantErr := errors.New("health down")
		f.health.clearErrs[keyUnreachable] = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("runs timer, change resets backoff, hint runs passOne, and stops on cancel", func(t *testing.T) {
		f := newRunFixture()
		f.host.vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
		f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.interval = time.Minute

		ctx, cancel := context.WithCancel(t.Context())
		passNum := 0
		f.pass.fn = func(_ context.Context, _ domain.VaultID) error {
			passNum++
			if passNum == 1 {
				// First passAll fails -> enters backoff (failures=1, backoff=1m)
				return sessiondomain.ErrUnreachable
			}
			return nil
		}

		waitNum := 0
		f.clock.waitFn = func(wctx context.Context, d time.Duration) error {
			waitNum++
			switch waitNum {
			case 1:
				// Backing off: send Changed to reset backoff and run passOne
				f.changed <- "v1"
				<-wctx.Done()
				return wctx.Err()
			case 2:
				// Backoff was reset by Changed, so Hinted is active again
				f.hinted <- "v1"
				<-wctx.Done()
				return wctx.Err()
			case 3:
				// Timer wakes passAll
				f.clock.Advance(d)
				return nil
			default:
				cancel()
				<-wctx.Done()
				return wctx.Err()
			}
		}

		err := f.uc.Execute(ctx)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Execute() err = %v, want context.Canceled", err)
		}
		if passNum != 4 {
			t.Fatalf("passNum = %d, want 4 (initial fail, change, hint, timer)", passNum)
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
			f.host.vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
			f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
			passes := 0
			f.pass.fn = func(context.Context, domain.VaultID) error {
				passes++
				return sessiondomain.RateLimitedError{RetryAfter: tc.retryAfter, Cause: errors.New("too many requests")}
			}
			ctx, cancel := context.WithCancel(t.Context())
			var firstWait time.Duration
			f.clock.waitFn = func(wctx context.Context, d time.Duration) error {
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
			if len(f.health.reported) != 1 || !strings.Contains(f.health.reported[0].Detail, tc.want.String()) {
				t.Errorf("reported = %+v, want the wait of %v in the detail", f.health.reported, tc.want)
			}
		})
	}
}

func TestRunSyncPassesOnAChangeOfFilesOnlyAfterTheRetryAfterOfTheServer(t *testing.T) {
	f := newRunFixture()
	ctx, cancel := context.WithCancel(t.Context())
	f.host.vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	start := f.clock.Now()
	var passedAt []time.Duration
	f.pass.fn = func(context.Context, domain.VaultID) error {
		passedAt = append(passedAt, f.clock.Now().Sub(start))
		if len(passedAt) == 2 {
			cancel()
		}
		return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
	}
	waits := 0
	f.clock.waitFn = func(wctx context.Context, d time.Duration) error {
		waits++
		if waits > 1 {
			<-wctx.Done()
			return wctx.Err()
		}
		f.changed <- "v1"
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

func TestRunSyncWaitsTheLongestRetryAfterOfEveryVaultTheServerLimited(t *testing.T) {
	for _, tc := range []struct {
		name  string
		first error
	}{
		{"after a vault that failed otherwise", errors.New("disk full")},
		{"after a vault with a shorter wait", sessiondomain.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("too many requests")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newRunFixture()
			f.host.vaults = []domain.Vault{{ID: "v1", Name: "Notes"}, {ID: "v2", Name: "Journal"}}
			f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
			f.links.links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
			f.pass.fn = func(_ context.Context, id domain.VaultID) error {
				if id == "v1" {
					return tc.first
				}
				return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
			}
			ctx, cancel := context.WithCancel(t.Context())
			var firstWait time.Duration
			f.clock.waitFn = func(wctx context.Context, d time.Duration) error {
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
	f.host.vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
	f.links.links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.warn.err = sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many requests")}
	ctx, cancel := context.WithCancel(t.Context())
	var firstWait time.Duration
	f.clock.waitFn = func(wctx context.Context, d time.Duration) error {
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
