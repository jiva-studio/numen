package syncvault

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/syncvaulttest"
)

// The longest Retry-After of a server that limits the calls the round honors, and the key of its warning that the
// server is away.
const (
	longestRetryAfter = 5 * time.Minute
	keyUnreachable    = "server-unreachable"
)

// runFixture is the loop over a real round, with fakes of the pass, the host, the links, the health items, the clock,
// the jitter and the subscription warning.
type runFixture struct {
	pass     *syncvaulttest.LoopPass
	host     *syncvaulttest.LoopHost
	links    *syncvaulttest.Links
	health   *syncvaulttest.LoopHealth
	clock    *syncvaulttest.LoopClock
	jitter   *syncvaulttest.Jitter
	warn     *syncvaulttest.Warner
	interval time.Duration
	changed  chan domain.VaultID
	hinted   chan domain.VaultID
	uc       *RunSync
}

func newRunFixture() *runFixture {
	f := &runFixture{
		pass: &syncvaulttest.LoopPass{}, host: &syncvaulttest.LoopHost{}, links: syncvaulttest.NewLinks(), health: syncvaulttest.NewLoopHealth(),
		clock:  &syncvaulttest.LoopClock{Time: time.Date(2026, time.November, 30, 12, 0, 0, 0, time.UTC)},
		jitter: &syncvaulttest.Jitter{}, warn: &syncvaulttest.Warner{}, interval: time.Minute,
		changed: make(chan domain.VaultID, 4), hinted: make(chan domain.VaultID, 4), uc: nil,
	}
	f.uc = NewRunSync(RunDeps{
		Round: round.NewRound(round.Deps{
			Pass: f.pass, Host: f.host, Links: f.links, Health: f.health, Warn: f.warn,
			Describe: func(err error) string { return "desc:" + err.Error() },
			Report:   func(context.Context, domain.VaultID, error) {},
		}),
		Clock: f.clock, Jitter: f.jitter, Interval: func() time.Duration { return f.interval }, Changed: f.changed, Hinted: f.hinted,
	})
	return f
}

func TestRunSyncGetBackoffAndReschedule(t *testing.T) {
	f := newRunFixture()
	f.interval = time.Minute
	f.jitter.PickFn = func(limit time.Duration) time.Duration { return limit / 2 }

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
	f.jitter.PickFn = func(_ time.Duration) time.Duration { return 0 }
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

func TestRunSyncWait(t *testing.T) {
	t.Run("clamps negative wait to zero and returns wakeTimer", func(t *testing.T) {
		f := newRunFixture()
		f.clock.WaitFn = func(_ context.Context, _ time.Duration) error { return nil }

		id, kind, err := f.uc.wait(t.Context(), f.clock.Now().Add(-time.Minute), false)
		if id != "" || kind != wakeTimer || err != nil {
			t.Fatalf("wait() = (%q, %v, %v), want (\"\", wakeTimer, nil)", id, kind, err)
		}
		if len(f.clock.Waits) != 1 || f.clock.Waits[0] != 0 {
			t.Fatalf("waits = %v, want [0]", f.clock.Waits)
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
		f.clock.WaitFn = func(ctx context.Context, _ time.Duration) error {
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
		f.clock.WaitFn = func(_ context.Context, _ time.Duration) error { return nil }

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
		f.health.ClearErrs[keyUnreachable] = wantErr

		err := f.uc.Execute(t.Context())
		if !errors.Is(err, wantErr) {
			t.Fatalf("Execute() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("runs timer, change resets backoff, hint runs passOne, and stops on cancel", func(t *testing.T) {
		f := newRunFixture()
		f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.interval = time.Minute

		ctx, cancel := context.WithCancel(t.Context())
		passNum := 0
		f.pass.Run = func(_ context.Context, _ domain.VaultID) error {
			passNum++
			if passNum == 1 {
				// First passAll fails -> enters backoff (failures=1, backoff=1m)
				return sessiondomain.ErrUnreachable
			}
			return nil
		}

		waitNum := 0
		f.clock.WaitFn = func(wctx context.Context, d time.Duration) error {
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
			f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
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
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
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
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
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

