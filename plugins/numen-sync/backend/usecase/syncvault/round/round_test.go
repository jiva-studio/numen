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
	sessiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/contact"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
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
		Describe: func(err error) (string, map[string]string) { return "desc:" + err.Error(), nil },
		Report: func(_ context.Context, vault domain.VaultID, err error) {
			f.reportsMu.Lock()
			f.reports = append(f.reports, roundReport{vault: vault, err: err})
			f.reportsMu.Unlock()
		},
	})
	return f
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
		outcome, err := f.uc.ReadSubscription(t.Context(), true)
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
		if item.Key != keyFailed || item.Text != "health.vaultSyncFailed" || item.Params["vault"] != strings.Repeat("a", maxName) ||
			len([]rune(item.Detail)) != maxDetail || item.Severity != health.Warning {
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

func TestRound_KeepsTheFailureOfEachVaultUntilAPassOverItSucceeds(t *testing.T) {
	f := newRoundFixture()
	f.links.Links["garden"], f.links.Links["recipes"] = vaultlink.Link{}, vaultlink.Link{}
	failures := map[domain.VaultID]error{"garden": sessiondomain.ErrUnreachable, "recipes": errors.New("disk is full")}
	f.pass.Run = func(_ context.Context, id domain.VaultID) error { return failures[id] }
	pass := func(id domain.VaultID) {
		t.Helper()
		if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: id, Name: string(id)}, true, false); err != nil {
			t.Fatalf("PassVault(%s): %v", id, err)
		}
	}
	check := func(id domain.VaultID, want string) {
		t.Helper()
		if got := f.uc.GetFailure(id); got.Text != want {
			t.Errorf("GetFailure(%s) = %q, want %q", id, got.Text, want)
		}
	}
	check("garden", "")
	pass("garden")
	pass("recipes")
	check("garden", "desc:"+sessiondomain.ErrUnreachable.Error())
	check("recipes", "desc:disk is full")

	delete(failures, "garden")
	pass("garden")
	check("garden", "")
	check("recipes", "desc:disk is full")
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
		if len(f.health.Reported) != 1 || f.health.Reported[0].Params["vault"] != "Journal" {
			t.Fatalf("reported = %+v, want the failure of Journal", f.health.Reported)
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
		if read, readErr := f.uc.ReadSubscription(t.Context(), true); read.IsFailed || readErr != nil {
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
	if last.Key != keyFailed || last.Params["vault"] != "Journal" || last.Detail != "desc:disk full" {
		t.Fatalf("last warning = %+v, want the failure of Journal", last)
	}
}

func TestFinishVault_TruncatesTheVaultNameToSixtyRunesAndTheDetailToFiveHundred(t *testing.T) {
	for _, one := range []struct {
		name, wantName     string
		detail, wantDetail string
	}{
		{name: strings.Repeat("я", 60), wantName: strings.Repeat("я", 60), detail: strings.Repeat("e", 495), wantDetail: "desc:" + strings.Repeat("e", 495)},
		{name: strings.Repeat("я", 61), wantName: strings.Repeat("я", 60), detail: strings.Repeat("e", 496), wantDetail: "desc:" + strings.Repeat("e", 495)},
	} {
		f := newRoundFixture()
		failed := &failure{vault: domain.Vault{ID: "v1", Name: one.name}, err: errors.New(one.detail)}
		if _, err := finishVault(t.Context(), f.uc, "v1", failed, true, false); err != nil {
			t.Fatal(err)
		}
		item := f.health.Reported[0]
		if got := item.Params["vault"]; got != one.wantName {
			t.Errorf("vault of a name of %d runes = %q, want %q", len([]rune(one.name)), got, one.wantName)
		}
		if item.Detail != one.wantDetail {
			t.Errorf("detail of %d runes = %d runes, want %d", len([]rune(one.detail))+5, len([]rune(item.Detail)), len([]rune(one.wantDetail)))
		}
	}
}

func TestClearRefused_ClearsTheRefusedWarningAndReturnsItsError(t *testing.T) {
	f := newRoundFixture()
	wantErr := errors.New("host gone")
	f.health.ClearErrs[subscriptiondomain.RefusedKey] = wantErr

	if err := f.uc.ClearRefused(t.Context()); !errors.Is(err, wantErr) {
		t.Fatalf("ClearRefused() = %v, want %v", err, wantErr)
	}
	if !slices.Equal(f.health.Cleared, []string{subscriptiondomain.RefusedKey}) {
		t.Errorf("cleared = %v, want [%s]", f.health.Cleared, subscriptiondomain.RefusedKey)
	}
}

func TestListVaults_ReturnsTheErrorOfClearingTheWarningsOfNoVault(t *testing.T) {
	f := newRoundFixture()
	wantErr := errors.New("host gone")
	f.health.ClearErrs[keyUnreachable] = wantErr

	vaults, isFailed, err := f.uc.ListVaults(t.Context())
	if vaults != nil || isFailed || !errors.Is(err, wantErr) {
		t.Fatalf("ListVaults() = (%v, %v, %v), want (nil, false, %v)", vaults, isFailed, err, wantErr)
	}
}

func TestListVaults_ReturnsTheCancelWithoutAFailureWhenTheListingFailsAfterIt(t *testing.T) {
	f := newRoundFixture()
	f.host.Err = errors.New("host down")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	vaults, isFailed, err := f.uc.ListVaults(ctx)
	if vaults != nil || isFailed || !errors.Is(err, context.Canceled) {
		t.Fatalf("ListVaults() = (%v, %v, %v), want (nil, false, context.Canceled)", vaults, isFailed, err)
	}
	if len(f.health.Reported) != 0 {
		t.Errorf("reported = %+v, want none", f.health.Reported)
	}
}

func TestListVaults_ChangesNoWarningWhileNoFailedVaultIsRemoved(t *testing.T) {
	f := newRoundFixture()
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}}

	vaults, isFailed, err := f.uc.ListVaults(t.Context())
	if len(vaults) != 1 || isFailed || err != nil {
		t.Fatalf("ListVaults() = (%v, %v, %v), want the one vault", vaults, isFailed, err)
	}
	if len(f.health.Cleared) != 0 || len(f.health.Reported) != 0 {
		t.Errorf("cleared %v and reported %+v, want the warnings untouched", f.health.Cleared, f.health.Reported)
	}
}

func TestListVaults_ClearsTheWarningsWhenTheHostHasNoVault(t *testing.T) {
	f := newRoundFixture()

	if _, isFailed, err := f.uc.ListVaults(t.Context()); isFailed || err != nil {
		t.Fatalf("ListVaults() = (%v, %v), want (false, nil)", isFailed, err)
	}
	if !slices.Equal(f.health.Cleared, []string{keyUnreachable, keyFailed}) {
		t.Errorf("cleared = %v, want [%s %s]", f.health.Cleared, keyUnreachable, keyFailed)
	}
}

func TestListVaults_KeepsTheFailureOfAVaultListedAfterTheFirst(t *testing.T) {
	f := newRoundFixture()
	v1 := domain.Vault{ID: "v1", Name: "Journal"}
	v2 := domain.Vault{ID: "v2", Name: "Lectures"}
	f.host.Vaults = []domain.Vault{v1, v2}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("disk full") }
	if _, err := f.uc.PassVault(t.Context(), v2, true, true); err != nil {
		t.Fatal(err)
	}

	if _, _, err := f.uc.ListVaults(t.Context()); err != nil {
		t.Fatal(err)
	}
	if len(f.health.Cleared) != 0 || len(f.health.Reported) != 1 {
		t.Errorf("cleared %v and reported %+v, want the failure of Lectures kept", f.health.Cleared, f.health.Reported)
	}
}

func TestPassVault_ReadsTheSubscriptionOnlyAfterAConnectedPass(t *testing.T) {
	f := newRoundFixture()
	f.warn.Err = errors.New("subscription unread")

	outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true)
	if outcome.IsFailed || err != nil {
		t.Fatalf("PassVault() of a vault not connected = (%+v, %v), want no failure", outcome, err)
	}
	if f.warn.Calls != 0 {
		t.Errorf("warn.calls after a pass over a vault not connected = %d, want 0", f.warn.Calls)
	}
}

func TestPassVault_FailsWhenTheSubscriptionReadAfterAConnectedPassFails(t *testing.T) {
	f := newRoundFixture()
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	wantErr := errors.New("subscription unread")
	f.warn.Err = wantErr

	outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true)
	if !outcome.IsFailed || err != nil {
		t.Fatalf("PassVault() = (%+v, %v), want failed", outcome, err)
	}
	if len(f.reports) != 1 || f.reports[0].vault != "" || !errors.Is(f.reports[0].err, wantErr) {
		t.Errorf("reports = %+v, want the subscription error over no vault", f.reports)
	}
}

func TestPassVault_ReportsTheErrorOfAFailedPassWithItsVault(t *testing.T) {
	f := newRoundFixture()
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	wantErr := errors.New("disk full")
	f.pass.Run = func(context.Context, domain.VaultID) error { return wantErr }

	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1", Name: "Journal"}, true, true); err != nil {
		t.Fatal(err)
	}
	if len(f.reports) != 1 || f.reports[0].vault != "v1" || !errors.Is(f.reports[0].err, wantErr) {
		t.Errorf("reports = %+v, want the error of v1", f.reports)
	}
}

func TestPassVault_CountsAPassWhoseWritesAreRefusedAsConnected(t *testing.T) {
	f := newRoundFixture()
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.pass.Run = func(context.Context, domain.VaultID) error { return subscriptiondomain.ErrWritesRefused }

	outcome, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, false)
	if err != nil || outcome.IsFailed || !outcome.IsRefused || !outcome.IsConnected {
		t.Fatalf("PassVault() = (%+v, %v), want a connected refused pass", outcome, err)
	}
}

func TestPassVault_NamesTheFailedVaultFromTheHostListing(t *testing.T) {
	for _, one := range []struct {
		listed    []domain.Vault
		wantText  string
		wantVault string
	}{
		{listed: []domain.Vault{{ID: "v0", Name: "Lectures"}, {ID: "v1", Name: "Journal"}}, wantText: "health.vaultSyncFailed", wantVault: "Journal"},
		{listed: []domain.Vault{{ID: "v0", Name: "Lectures"}}, wantText: textFailed},
	} {
		f := newRoundFixture()
		f.host.Vaults = one.listed
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("disk full") }

		if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true); err != nil {
			t.Fatal(err)
		}
		if got := f.health.Reported[0]; got.Text != one.wantText || got.Params["vault"] != one.wantVault {
			t.Errorf("item with the host listing %v = %+v, want %q of the vault %q", one.listed, got, one.wantText, one.wantVault)
		}
	}
}

func newUnreachableRound(t *testing.T) (*roundFixture, *bool) {
	t.Helper()
	f := newRoundFixture()
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}, {ID: "v2", Name: "Lectures"}, {ID: "v3", Name: "Recipes"}}
	for _, id := range []domain.VaultID{"v1", "v2", "v3"} {
		f.links.Links[id] = vaultlink.Link{RemoteVaultID: "r-" + string(id)}
	}
	isLecturesFailing := true
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		switch {
		case id == "v1":
			return sessiondomain.ErrUnreachable
		case id == "v2" && isLecturesFailing:
			return errors.New("disk full")
		}
		return nil
	}
	for _, id := range []domain.VaultID{"v1", "v2"} {
		if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: id}, true, true); err != nil {
			t.Fatal(err)
		}
	}
	return f, &isLecturesFailing
}

func TestPassVault_KeepsTheUnreachableWarningWhileAVaultStillFailsToReachTheServer(t *testing.T) {
	f, _ := newUnreachableRound(t)
	f.health.Cleared = nil

	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v3"}, true, true); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(f.health.Cleared, keyUnreachable) {
		t.Errorf("cleared = %v, want %s kept while Journal cannot reach the server", f.health.Cleared, keyUnreachable)
	}
	last := f.health.Reported[len(f.health.Reported)-1]
	if last.Key != keyFailed || last.Params["vault"] != "Lectures" || last.Detail != "desc:disk full" {
		t.Errorf("last warning = %+v, want the failure of Lectures", last)
	}
}

func TestPassVault_ClearsTheFailureWarningWhenOnlyAnUnreachableVaultIsLeft(t *testing.T) {
	f, isLecturesFailing := newUnreachableRound(t)
	*isLecturesFailing = false
	reported := len(f.health.Reported)
	f.health.Cleared = nil

	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v2"}, true, true); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(f.health.Cleared, []string{keyFailed}) {
		t.Errorf("cleared = %v, want [%s]", f.health.Cleared, keyFailed)
	}
	if len(f.health.Reported) != reported {
		t.Errorf("reported = %+v, want no warning raised", f.health.Reported[reported:])
	}
}

func TestPassVault_ClearsTheUnreachableWarningOnceNoFailureIsOfTheServerBeingAway(t *testing.T) {
	f := newRoundFixture()
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}, {ID: "v2", Name: "Lectures"}}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		if id == "v1" {
			return errors.New("disk full")
		}
		return nil
	}
	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, true); err != nil {
		t.Fatal(err)
	}
	wantErr := errors.New("host gone")
	f.health.ClearErrs[keyUnreachable] = wantErr

	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v2"}, true, true); !errors.Is(err, wantErr) {
		t.Fatalf("PassVault() = %v, want %v", err, wantErr)
	}
	if !slices.Equal(f.health.Cleared, []string{keyUnreachable}) {
		t.Errorf("cleared = %v, want [%s]", f.health.Cleared, keyUnreachable)
	}
}

func TestFinishVault_ReturnsAnEmptyOutcomeOnceCanceled(t *testing.T) {
	f := newRoundFixture()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	limited := &failure{vault: domain.Vault{ID: "v1"}, err: sessiondomain.RateLimitedError{RetryAfter: time.Minute, Cause: errors.New("too many calls")}}

	outcome, err := finishVault(ctx, f.uc, "v1", limited, true, true)
	if outcome != (ports.PassOutcome{}) || !errors.Is(err, context.Canceled) {
		t.Fatalf("finishVault() = (%+v, %v), want an empty outcome and context.Canceled", outcome, err)
	}
}

func TestReadSubscription_DoesNotReadOnceCanceled(t *testing.T) {
	f := newRoundFixture()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := f.uc.ReadSubscription(ctx, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadSubscription() = %v, want context.Canceled", err)
	}
	if f.warn.Calls != 0 {
		t.Errorf("warn.calls = %d, want 0", f.warn.Calls)
	}
}

func TestPassVault_RecordsWhetherTheServerWasReached(t *testing.T) {
	f := newRoundFixture()
	met := contact.New()
	f.uc.warnings.contact = met
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	var mu sync.Mutex
	isAway := true
	f.pass.Run = func(context.Context, domain.VaultID) error {
		mu.Lock()
		defer mu.Unlock()
		if isAway {
			return sessiondomain.ErrUnreachable
		}
		return nil
	}

	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, false); err != nil {
		t.Fatal(err)
	}
	if err := met.GetFailure(); !errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("contact after a pass that found the server away = %v, want %v", err, sessiondomain.ErrUnreachable)
	}
	mu.Lock()
	isAway = false
	mu.Unlock()
	if _, err := f.uc.PassVault(t.Context(), domain.Vault{ID: "v1"}, true, false); err != nil {
		t.Fatal(err)
	}
	if err := met.GetFailure(); err != nil {
		t.Errorf("contact after a connected pass = %v, want the server reached", err)
	}
}

func TestFinishVault_ReturnsTheErrorOfRaisingAWarning(t *testing.T) {
	for _, cause := range []error{sessiondomain.ErrUnreachable, errors.New("disk full")} {
		f := newRoundFixture()
		wantErr := errors.New("host gone")
		f.health.ReportErr = wantErr

		outcome, err := finishVault(t.Context(), f.uc, "v1", &failure{vault: domain.Vault{ID: "v1"}, err: cause}, true, false)
		if !outcome.IsFailed || !errors.Is(err, wantErr) {
			t.Errorf("finishVault() of %v = (%+v, %v), want failed with %v", cause, outcome, err, wantErr)
		}
	}
}
