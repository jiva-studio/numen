package round

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	sessiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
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
	pass    *syncvaulttest.LoopPass
	host    *syncvaulttest.LoopHost
	links   *syncvaulttest.Links
	health  *syncvaulttest.LoopHealth
	warn    *syncvaulttest.Warner
	reports []roundReport
	uc      *Round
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
			f.reports = append(f.reports, roundReport{vault: vault, err: err})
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
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
		if len(f.pass.Calls) != 0 {
			t.Fatalf("Pass.Execute should not be called")
		}
	})

	t.Run("received share success returns not connected", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
		if len(f.pass.Calls) != 1 {
			t.Fatalf("Pass.Execute calls = %d, want 1", len(f.pass.Calls))
		}
	})

	t.Run("received share ErrEnded is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return share.ErrEnded }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("received share ErrPassCanceled is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return ports.ErrPassCanceled }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("received share ErrNotConnected is suppressed", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		f.pass.Run = func(context.Context, domain.VaultID) error { return vaultlink.ErrNotConnected }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("received share other error is returned with isConnected false", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}
		wantErr := errors.New("share fail")
		f.pass.Run = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || !errors.Is(err, wantErr) {
			t.Fatalf("passVault() = (%v, %v), want (false, %v)", isConn, err, wantErr)
		}
	})

	t.Run("synced vault ErrNotConnected from Pass returns false nil", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return vaultlink.ErrNotConnected }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (false, nil)", isConn, err)
		}
	})

	t.Run("synced vault ErrPassCanceled from Pass returns false nil without failure or warning", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Notes"}}
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return ports.ErrPassCanceled }
		isFailed, err := f.uc.PassAll(t.Context(), true)
		if isFailed || err != nil {
			t.Fatalf("PassAll() = (%v, %v), want (false, nil)", isFailed, err)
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
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if !isConn || err != nil {
			t.Fatalf("passVault() = (%v, %v), want (true, nil)", isConn, err)
		}
	})

	t.Run("synced vault error returns true err", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		wantErr := errors.New("sync boom")
		f.pass.Run = func(context.Context, domain.VaultID) error { return wantErr }
		isConn, err := f.uc.passVault(t.Context(), "v1", true)
		if !isConn || !errors.Is(err, wantErr) {
			t.Fatalf("passVault() = (%v, %v), want (true, %v)", isConn, err, wantErr)
		}
	})
}

func TestRoundPickAndFinish(t *testing.T) {
	t.Run("pick reports all failures and prefers first unreachable", func(t *testing.T) {
		f := newRoundFixture()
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
		f := newRoundFixture()
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		isFailed, err := f.uc.finish(ctx, nil, true)
		if isFailed || !errors.Is(err, context.Canceled) {
			t.Fatalf("finish() = (%v, %v), want (false, context.Canceled)", isFailed, err)
		}
		if f.warn.Calls != 0 || len(f.health.Cleared) != 0 || len(f.health.Reported) != 0 {
			t.Fatalf("finish should not call warn or health when canceled")
		}
	})

	t.Run("finish clears health when no connected vault without calling Warn", func(t *testing.T) {
		f := newRoundFixture()
		isFailed, err := f.uc.finish(t.Context(), nil, false)
		if isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (false, nil)", isFailed, err)
		}
		if f.warn.Calls != 0 {
			t.Fatalf("warn.calls = %d, want 0", f.warn.Calls)
		}
		if len(f.health.Cleared) != 2 || f.health.Cleared[0] != keyUnreachable || f.health.Cleared[1] != keyFailed {
			t.Fatalf("cleared = %v, want [%s %s]", f.health.Cleared, keyUnreachable, keyFailed)
		}
	})

	t.Run("finish runs Warn when connected and reports Warn failure", func(t *testing.T) {
		f := newRoundFixture()
		wantErr := errors.New("sub check failed")
		f.warn.Err = wantErr
		isFailed, err := f.uc.finish(t.Context(), nil, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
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

	t.Run("finish raises unreachable warning", func(t *testing.T) {
		f := newRoundFixture()
		isFailed, err := f.uc.finish(t.Context(), &failure{vault: domain.Vault{ID: "v1", Name: "Notes"}, err: sessiondomain.ErrUnreachable}, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.Reported) != 1 {
			t.Fatalf("len(reported) = %d, want 1", len(f.health.Reported))
		}
		item := f.health.Reported[0]
		if item.Key != keyUnreachable || item.Detail != "" || item.Severity != health.Warning {
			t.Fatalf("item = %+v", item)
		}
	})

	t.Run("finish formats vault name and truncates name and detail", func(t *testing.T) {
		f := newRoundFixture()
		longName := strings.Repeat("a", maxName+15)
		longErr := errors.New(strings.Repeat("e", maxDetail+25))
		isFailed, err := f.uc.finish(t.Context(), &failure{vault: domain.Vault{ID: "v1", Name: longName}, err: longErr}, true)
		if !isFailed || err != nil {
			t.Fatalf("finish() = (%v, %v), want (true, nil)", isFailed, err)
		}
		item := f.health.Reported[0]
		wantText := "Could not sync the vault «" + strings.Repeat("a", maxName) + "»"
		if item.Key != keyFailed || item.Text != wantText || len([]rune(item.Detail)) != maxDetail || item.Severity != health.Warning {
			t.Fatalf("item = %+v (detail runes=%d)", item, len([]rune(item.Detail)))
		}
	})

	t.Run("clear returns first error and stops", func(t *testing.T) {
		f := newRoundFixture()
		wantErr := errors.New("clear failed")
		f.health.ClearErrs[keyUnreachable] = wantErr
		if err := f.uc.warnings.clear(t.Context()); !errors.Is(err, wantErr) {
			t.Fatalf("clear() err = %v, want %v", err, wantErr)
		}
		if len(f.health.Cleared) != 1 {
			t.Fatalf("cleared = %v, want only first key", f.health.Cleared)
		}
	})
}

func TestRoundPassAllAndPassOne(t *testing.T) {
	t.Run("passAll handles GetVaults error", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Err = errors.New("host down")
		isFailed, err := f.uc.PassAll(t.Context(), true)
		if !isFailed || err != nil {
			t.Fatalf("PassAll() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.Reported) != 1 || f.health.Reported[0].Text != textFailed {
			t.Fatalf("reported = %+v", f.health.Reported)
		}
	})

	t.Run("passOne resolves vault name on error", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}}
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		isFailed, err := f.uc.PassOne(t.Context(), "v1", true)
		if !isFailed || err != nil {
			t.Fatalf("PassOne() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.Reported) != 1 || !strings.Contains(f.health.Reported[0].Text, "Journal") {
			t.Fatalf("reported = %+v, want Journal in text", f.health.Reported)
		}
	})

	t.Run("passOne falls back to generic text when GetVaults fails or vault missing", func(t *testing.T) {
		f := newRoundFixture()
		f.host.Err = errors.New("no host")
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
		f.pass.Run = func(context.Context, domain.VaultID) error { return errors.New("boom") }

		isFailed, err := f.uc.PassOne(t.Context(), "v1", true)
		if !isFailed || err != nil {
			t.Fatalf("PassOne() = (%v, %v), want (true, nil)", isFailed, err)
		}
		if len(f.health.Reported) != 1 || f.health.Reported[0].Text != textFailed {
			t.Fatalf("reported = %+v, want %q", f.health.Reported, textFailed)
		}
	})

	t.Run("passOne success does not list vaults", func(t *testing.T) {
		f := newRoundFixture()
		f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}

		isFailed, err := f.uc.PassOne(t.Context(), "v1", true)
		if isFailed || err != nil {
			t.Fatalf("PassOne() = (%v, %v), want (false, nil)", isFailed, err)
		}
		if f.host.Calls != 0 {
			t.Fatalf("GetVaults calls = %d, want 0", f.host.Calls)
		}
	})
}

func TestPassVault_RecordsTheServerAsReachedAfterAReceivedSharePass(t *testing.T) {
	f := newRoundFixture()
	met := contact.New()
	met.Record(sessiondomain.ErrUnreachable)
	f.uc.warnings.contact = met
	f.links.Links["v1"] = vaultlink.Link{Kind: vaultlink.KindReceived}

	if _, err := f.uc.passVault(t.Context(), "v1", true); err != nil {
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

	if _, err := f.uc.passVault(t.Context(), "v1", true); err != nil {
		t.Fatalf("passVault() error = %v", err)
	}
	if err := met.GetFailure(); !errors.Is(err, sessiondomain.ErrUnreachable) {
		t.Errorf("contact after skipping an ended share = %v, want %v kept", err, sessiondomain.ErrUnreachable)
	}
}

func TestPassAll_StopsAtTheFirstVaultTheServerLimits(t *testing.T) {
	f := newRoundFixture()
	f.host.Vaults = []domain.Vault{{ID: "v1", Name: "Journal"}, {ID: "v2", Name: "Lectures"}}
	f.links.Links["v1"] = vaultlink.Link{RemoteVaultID: "r1"}
	f.links.Links["v2"] = vaultlink.Link{RemoteVaultID: "r2"}
	var passed []domain.VaultID
	f.pass.Run = func(_ context.Context, id domain.VaultID) error {
		passed = append(passed, id)
		return sessiondomain.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many calls")}
	}

	if _, err := f.uc.PassAll(t.Context(), true); err != nil {
		t.Fatal(err)
	}

	if len(passed) != 1 || passed[0] != "v1" {
		t.Errorf("passes = %v, want [v1]: the server limits the account, not the vault", passed)
	}
	if got := f.uc.GetRetryAfter(); got != 4*time.Minute {
		t.Errorf("retry after = %v, want 4m", got)
	}
}
