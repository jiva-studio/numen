package round

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/syncvault/syncvaulttest"
)

type roundReport struct {
	vault domain.VaultID
	err   error
}

// roundFixture is a round whose passes send, over fakes of the pass, the host, the links, the health items and the
// subscription warning, with the reported errors of its passes.
type roundFixture struct {
	pass      *syncvaulttest.LoopPass
	host      *syncvaulttest.LoopHost
	links     *syncvaulttest.Links
	health    *syncvaulttest.LoopHealth
	warn      *syncvaulttest.Warner
	reportsMu sync.Mutex
	reports   []roundReport
	uc        *Round
}

func newRoundFixture() *roundFixture {
	f := &roundFixture{
		pass: &syncvaulttest.LoopPass{}, host: &syncvaulttest.LoopHost{}, links: syncvaulttest.NewLinks(), health: syncvaulttest.NewLoopHealth(),
		warn: &syncvaulttest.Warner{}, reports: nil, uc: nil,
	}
	f.uc = NewRound(Deps{
		Pass: f.pass, Host: f.host, Links: f.links, Health: f.health, Warn: f.warn,
		Describe: func(err error) string { return "desc:" + err.Error() },
		Report: func(_ context.Context, vault domain.VaultID, err error) {
			f.reportsMu.Lock()
			f.reports = append(f.reports, roundReport{vault: vault, err: err})
			f.reportsMu.Unlock()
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

func TestRoundPassVault(t *testing.T) {
	t.Run("not connected link skips Pass.Execute", func(t *testing.T) {
		f := newRoundFixture()
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
		if len(f.pass.Calls) != 0 {
			t.Fatalf("Pass.Execute should not be called")
		}
	})

	t.Run("received share success returns not connected", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
		if len(f.pass.Calls) != 1 {
			t.Fatalf("Pass.Execute calls = %d, want 1", len(f.pass.Calls))
		}
	})

	t.Run("received share ErrEnded is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return share.ErrEnded }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
	})

	t.Run("received share ErrPassCanceled is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return ports.ErrPassCanceled }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
	})

	t.Run("received share ErrNotConnected is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return vaultlink.ErrNotConnected }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
	})

	t.Run("received share other error is returned with isConnected false", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		wantErr := errors.New("share fail")
		f.pass.Run = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || !errors.Is(err, wantErr) {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, %v)", isConn, isRefused, err, wantErr)
		}
	})

	t.Run("synced vault ErrNotConnected from Pass returns false nil", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return vaultlink.ErrNotConnected }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (false, false, nil)", isConn, isRefused, err)
		}
	})

	t.Run("synced vault ErrPassCanceled from Pass returns false nil without failure or warning", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return ports.ErrPassCanceled }
		outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1", Name: "Notes"}, true, true)
		if outcome.IsFailed || err != nil {
			t.Fatalf("PassVault() = (%+v, %v), want no failure", outcome, err)
		}
		if len(f.reports) != 0 {
			t.Errorf("reports = %v, want none", f.reports)
		}
		if len(f.health.Reported) != 0 {
			t.Errorf("health warnings = %v, want none", f.health.Reported)
		}
	})

	t.Run("synced vault success returns true nil", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if !isConn || isRefused || err != nil {
			t.Fatalf("passVault() = (%v, %v, %v), want (true, false, nil)", isConn, isRefused, err)
		}
	})

	t.Run("synced vault error returns true err", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		wantErr := errors.New("sync boom")
		f.pass.Run = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, isRefused, err := f.uc.passVault(t.Context(), "v1", true)
		if !isConn || isRefused || !errors.Is(err, wantErr) {
			t.Fatalf("passVault() = (%v, %v, %v), want (true, false, %v)", isConn, isRefused, err, wantErr)
		}
	})
}

func TestRoundFinishVault(t *testing.T) {
	t.Run("stops early when context canceled", func(t *testing.T) {
		f := newRoundFixture()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		outcome, err := finishVault(ctx, f.uc, "v1", nil, true, false)
		if outcome.IsFailed || !errors.Is(err, context.Canceled) {
			t.Fatalf("finishVault() = (%+v, %v), want context.Canceled", outcome, err)
		}
		if f.warn.Calls != 0 || len(f.health.Cleared) != 0 || len(f.health.Reported) != 0 {
			t.Fatalf("finishVault should not call warn or health when canceled")
		}
	})

	t.Run("clears health when no connected vault without calling Warn", func(t *testing.T) {
		f := newRoundFixture()
		outcome, err := finishVault(t.Context(), f.uc, "v1", nil, false, false)
		if outcome.IsFailed || err != nil {
			t.Fatalf("finishVault() = (%+v, %v), want no failure", outcome, err)
		}
		if f.warn.Calls != 0 {
			t.Fatalf("warn.calls = %d, want 0", f.warn.Calls)
		}
		if len(f.health.Cleared) != 2 || f.health.Cleared[0] != keyUnreachable || f.health.Cleared[1] != keyFailed {
			t.Fatalf("cleared = %v, want [%s %s]", f.health.Cleared, keyUnreachable, keyFailed)
		}
	})

	t.Run("ReadSubscription runs Warn and reports Warn failure", func(t *testing.T) {
		f := newRoundFixture()
		wantErr := errors.New("sub check failed")
		f.warn.Err = wantErr
		outcome, err := f.uc.ReadSubscription(t.Context())
		if !outcome.IsFailed || err != nil {
			t.Fatalf("ReadSubscription() = (%+v, %v), want failed", outcome, err)
		}
		if f.warn.Calls != 1 {
			t.Fatalf("warn.calls = %d, want 1", f.warn.Calls)
		}
		if len(f.reports) != 1 || f.reports[0].vault != "" || !errors.Is(f.reports[0].err, wantErr) {
			t.Fatalf("reports = %+v", f.reports)
		}
		if len(f.health.Reported) != 1 || f.health.Reported[0].Key != keyFailed || f.health.Reported[0].Text != textFailed {
			t.Fatalf("reported = %+v", f.health.Reported)
		}
	})

	t.Run("raises unreachable warning", func(t *testing.T) {
		f := newRoundFixture()
		outcome, err := finishVault(t.Context(), f.uc, "v1", &failure{vault: domain.Vault{ID: "v1", Name: "Notes"}, err: sessiondomain.ErrUnreachable}, true, false)
		if !outcome.IsFailed || err != nil {
			t.Fatalf("finishVault() = (%+v, %v), want failed", outcome, err)
		}
		if len(f.health.Reported) != 1 {
			t.Fatalf("len(reported) = %d, want 1", len(f.health.Reported))
		}
		item := f.health.Reported[0]
		if item.Key != keyUnreachable || item.Detail != "" || item.Severity != health.Warning {
			t.Fatalf("item = %+v", item)
		}
	})

	t.Run("formats vault name and truncates name and detail", func(t *testing.T) {
		f := newRoundFixture()
		longName := strings.Repeat("a", maxName+15)
		longErr := errors.New(strings.Repeat("e", maxDetail+25))
		outcome, err := finishVault(t.Context(), f.uc, "v1", &failure{vault: domain.Vault{ID: "v1", Name: longName}, err: longErr}, true, false)
		if !outcome.IsFailed || err != nil {
			t.Fatalf("finishVault() = (%+v, %v), want failed", outcome, err)
		}
		item := f.health.Reported[0]
		wantText := "Could not sync the vault «" + strings.Repeat("a", maxName) + "»"
		if item.Key != keyFailed || item.Text != wantText || len([]rune(item.Detail)) != maxDetail || item.Severity != health.Warning {
			t.Fatalf("item = %+v (detail runes=%d)", item, len([]rune(item.Detail)))
		}
	})

	t.Run("clearing the warnings returns the first error and stops", func(t *testing.T) {
		f := newRoundFixture()
		wantErr := errors.New("clear failed")
		f.health.ClearErrs[keyUnreachable] = wantErr
		if err := raiseRemainingFailures(t.Context(), f.uc); !errors.Is(err, wantErr) {
			t.Fatalf("raiseRemainingFailures() err = %v, want %v", err, wantErr)
		}
		if len(f.health.Cleared) != 1 {
			t.Fatalf("cleared = %v, want only first key", f.health.Cleared)
		}
	})
}

func TestRoundListVaultsAndPassVault(t *testing.T) {
	t.Run("ListVaults handles GetVaults error", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Err = errors.New("host down")
		_, isFailed, err := f.uc.ListVaults(t.Context())
		if !isFailed || err != nil {
			t.Fatalf("ListVaults() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.Reported) != 1 || f.health.Reported[0].Text != textFailed {
			t.Fatalf("reported = %+v", f.health.Reported)
		}
	})

	t.Run("PassVault resolves vault name on error", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}}
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true)
		if !outcome.IsFailed || err != nil {
			t.Fatalf("PassVault() = (%+v, %v), want failed", outcome, err)
		}
		if len(f.health.Reported) != 1 || !strings.Contains(f.health.Reported[0].Text, "Journal") {
			t.Fatalf("reported = %+v, want Journal in text", f.health.Reported)
		}
	})

	t.Run("PassVault falls back to generic text when GetVaults fails or vault missing", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Err = errors.New("no host")
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true)
		if !outcome.IsFailed || err != nil {
			t.Fatalf("PassVault() = (%+v, %v), want failed", outcome, err)
		}
		if len(f.health.Reported) != 1 || f.health.Reported[0].Text != textFailed {
			t.Fatalf("reported = %+v, want %q", f.health.Reported, textFailed)
		}
	})

	t.Run("PassVault success does not list vaults", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}

		outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true)
		if outcome.IsFailed || err != nil {
			t.Fatalf("PassVault() = (%+v, %v), want no failure", outcome, err)
		}
		if f.host.Calls != 0 {
			t.Fatalf("GetVaults calls = %d, want 0", f.host.Calls)
		}
	})

	t.Run("PassVault of a round over every vault leaves the subscription to ReadSubscription", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}

		outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, false)
		if outcome.IsFailed || !outcome.IsConnected || err != nil {
			t.Fatalf("PassVault() = (%+v, %v), want a connected pass", outcome, err)
		}
		if f.warn.Calls != 0 {
			t.Fatalf("warn.calls after the pass = %d, want 0", f.warn.Calls)
		}
		if read, readErr := f.uc.ReadSubscription(t.Context()); read.IsFailed || readErr != nil {
			t.Fatalf("ReadSubscription() = (%+v, %v), want no failure", read, readErr)
		}
		if f.warn.Calls != 1 {
			t.Fatalf("warn.calls after ReadSubscription = %d, want 1", f.warn.Calls)
		}
	})
}

func TestPassVault_RecordsTheServerAsReachedAfterAReceivedSharePass(t *testing.T) {
	f := newRoundFixture()
	met := contact.New()
	met.Record(sessiondomain.ErrUnreachable)
	f.uc.warnings.contact = met
	f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}

	if _, _, err := f.uc.passVault(t.Context(), "v1", true); err != nil {
		t.Fatalf("passVault() error = %v", err)
	}
	if err := met.GetFailure(); err != nil {
		t.Errorf("contact after a received-share pass = %v, want the server reached", err)
	}
}

func TestPassVault_KeepsTheContactAfterSkippingAnEndedShare(t *testing.T) {
	f := newRoundFixture()
	met := contact.New()
	met.Record(sessiondomain.ErrUnreachable)
	f.uc.warnings.contact = met
	f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
	f.pass.Run = func(context.Context, domain.VaultID) error { return share.ErrEnded }

	if _, _, err := f.uc.passVault(t.Context(), "v1", true); err != nil {
		t.Fatalf("passVault() error = %v", err)
	}
	if err := met.GetFailure(); !errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("contact after skipping an ended share = %v, want %v kept", err, sessiondomain.ErrUnreachable)
	}
}

func TestPassVault_KeepsFailureWarningWhileAnotherVaultSucceedsAndClearsWhenItRecovers(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	v2 := domain.Vault{ID: "v2", Name: "Lectures"}
	f.host.Vaults = []domain.Vault{v1, v2}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	var failV1 sync.Mutex
	isV1Failing := true
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		failV1.Lock()
		failing := isV1Failing
		failV1.Unlock()
		if id == "v1" && failing {
			return errors.New("disk full")
		}
		return nil
	}

	out1, err := f.uc.PassVault(t.Context(), v1, true, true)
	if err != nil || !out1.IsFailed {
		t.Fatalf("PassVault(v1) = (%+v, %v), want failed", out1, err)
	}
	out2, err := f.uc.PassVault(t.Context(), v2, true, true)
	if err != nil || out2.IsFailed {
		t.Fatalf("PassVault(v2) = (%+v, %v), want success", out2, err)
	}
	if slices.Contains(f.health.Cleared, keyFailed) {
		t.Fatalf("cleared = %v, want %s kept while v1 is still failing", f.health.Cleared, keyFailed)
	}

	failV1.Lock()
	isV1Failing = false
	failV1.Unlock()
	out1, err = f.uc.PassVault(t.Context(), v1, true, true)
	if err != nil || out1.IsFailed {
		t.Fatalf("PassVault(v1) recovery = (%+v, %v), want success", out1, err)
	}
	if !slices.Contains(f.health.Cleared, keyFailed) {
		t.Fatalf("cleared = %v, want %s after v1 recovers", f.health.Cleared, keyFailed)
	}
}

func TestPassVault_ReturnsIndependentOutcomesForConcurrentVaultPasses(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	v2 := domain.Vault{ID: "v2", Name: "Lectures"}
	f.host.Vaults = []domain.Vault{v1, v2}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	ready := make(chan struct{})
	var arrived sync.WaitGroup
	arrived.Add(2)
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		arrived.Done()
		<-ready
		if id == "v1" {
			return subscriptiondomain.ErrWritesRefused
		}
		return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many calls")}
	}

	var out1, out2 ports.PassOutcome
	var err1, err2 error
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		out1, err1 = f.uc.PassVault(t.Context(), v1, true, true)
	}()
	go func() {
		defer wg.Done()
		out2, err2 = f.uc.PassVault(t.Context(), v2, true, true)
	}()
	arrived.Wait()
	close(ready)
	wg.Wait()

	if err1 != nil || out1.IsFailed || !out1.IsRefused || out1.RetryAfter != 0 {
		t.Errorf("v1 outcome = (%+v, %v), want refused without failure or retry-after", out1, err1)
	}
	if err2 != nil || !out2.IsFailed || out2.IsRefused || out2.RetryAfter != 4*time.Minute || out2.Limited == nil {
		t.Errorf("v2 outcome = (%+v, %v), want rate-limited with 4m retry-after", out2, err2)
	}
}

func TestListVaults_PrunesFailuresOfRemovedVaults(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	v2 := domain.Vault{ID: "v2", Name: "Lectures"}
	f.host.Vaults = []domain.Vault{v1, v2}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		if id == "v1" {
			return errors.New("disk full")
		}
		return nil
	}

	if _, err := f.uc.PassVault(t.Context(), v1, true, true); err != nil {
		t.Fatal(err)
	}
	f.host.Vaults = []domain.Vault{v2}
	if _, isFailed, err := f.uc.ListVaults(t.Context()); err != nil || isFailed {
		t.Fatalf("ListVaults() = (%v, %v), want (false, nil)", isFailed, err)
	}
	if len(f.health.Cleared) != 2 || f.health.Cleared[0] != keyUnreachable || f.health.Cleared[1] != keyFailed {
		t.Fatalf("cleared = %v, want [%s %s] after removed failing vault is pruned", f.health.Cleared, keyUnreachable, keyFailed)
	}
}

func TestListVaults_ClearsFailureWarningsWhenTheOnlyFailingVaultIsRemoved(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	f.host.Vaults = []domain.Vault{v1}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("disk full") }

	if _, err := f.uc.PassVault(t.Context(), v1, true, true); err != nil {
		t.Fatal(err)
	}
	f.host.Vaults = nil
	if _, isFailed, err := f.uc.ListVaults(t.Context()); err != nil || isFailed {
		t.Fatalf("ListVaults() = (%v, %v), want (false, nil)", isFailed, err)
	}
	if len(f.health.Cleared) != 2 || f.health.Cleared[0] != keyUnreachable || f.health.Cleared[1] != keyFailed {
		t.Fatalf("cleared = %v, want [%s %s] once no vault is left", f.health.Cleared, keyUnreachable, keyFailed)
	}
}

func TestPassVault_RaisesTheWarningOfAVaultStillFailingWhenAnotherRecovers(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	v2 := domain.Vault{ID: "v2", Name: "Lectures"}
	f.host.Vaults = []domain.Vault{v1, v2}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	var mu sync.Mutex
	isV2Failing := true
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		mu.Lock()
		defer mu.Unlock()
		if id == "v1" {
			return errors.New("disk full")
		}
		if isV2Failing {
			return errors.New("bad note")
		}
		return nil
	}

	for _, vault := range []domain.Vault{v1, v2} {
		if _, err := f.uc.PassVault(t.Context(), vault, true, true); err != nil {
			t.Fatal(err)
		}
	}
	mu.Lock()
	isV2Failing = false
	mu.Unlock()
	if _, err := f.uc.PassVault(t.Context(), v2, true, true); err != nil {
		t.Fatal(err)
	}

	last := f.health.Reported[len(f.health.Reported)-1]
	if last.Key != keyFailed || !strings.Contains(last.Text, "Journal") || last.Detail != "desc:disk full" {
		t.Fatalf("last warning = %+v, want the failure of Journal", last)
	}
}
