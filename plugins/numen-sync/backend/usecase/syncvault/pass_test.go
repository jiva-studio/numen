package syncvault

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/besthealth"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/subscription"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/round"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/syncvault/syncvaulttest"
)

// The keys of the warnings of a vault the steps of a pass raise.
const (
	keyWentBack               = "restore-went-back"
	keyConflicts              = "conflicts"
	keyUnverified             = "unverified-changes"
	keyUploadReservationsFull = "unfinished-uploads"
	keyStorageFull            = "storage-full"
	keyCaseClash              = "case-clash"
)

func TestPassRunStopsOnSweepAndPauseAndPullErrors(t *testing.T) {
	t.Run("sweep error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("sweep failed")
		f.sweep.Err = wantErr

		err := f.use.run(t.Context(), f.p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.pull.Calls) != 0 {
			t.Errorf("pull calls = %d, want 0", len(f.pull.Calls))
		}
	})

	t.Run("pending pause returns nil without pull", func(t *testing.T) {
		f := newPassFixture(t)
		f.pauses.Paused = true

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.Calls) != 0 {
			t.Errorf("pull calls = %d, want 0", len(f.pull.Calls))
		}
		if f.sweep.Calls != 1 {
			t.Errorf("sweeps = %d, want one before the pause ends the pass", f.sweep.Calls)
		}
	})

	t.Run("pause check error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("pause read failed")
		f.pauses.Err = wantErr

		err := f.use.run(t.Context(), f.p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
	})

	t.Run("pull error stops pass", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("pull failed")
		f.pull.Err = wantErr

		err := f.use.run(t.Context(), f.p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.scan.Inputs) != 0 {
			t.Errorf("scan calls = %d, want 0", len(f.scan.Inputs))
		}
	})

	t.Run("restore went back stops before push", func(t *testing.T) {
		f := newPassFixture(t)
		f.pull.Result = restore.PullResult{Verdict: restore.WentBack}

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.scan.Inputs) != 0 {
			t.Errorf("scan calls = %d, want 0", len(f.scan.Inputs))
		}
		if _, ok := f.health.Reported[healthkey.Create(keyWentBack, "vault-1")]; !ok {
			t.Errorf("missing went-back health warning")
		}
	})
}

func TestPassRunSettlesPushErrors(t *testing.T) {
	t.Run("quota exceeded raises storage full warning and returns nil", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		previous := healthkey.Create(keyUploadReservationsFull, "vault-1")
		f.health.Reported[previous] = health.Item{Key: previous}
		f.commit.Err = transfer.QuotaExceededError{Used: 100, Limit: 50}

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if _, ok := f.health.Reported[healthkey.Create(keyStorageFull, "vault-1")]; !ok {
			t.Errorf("missing storage-full health warning")
		}
		if _, present := f.health.Reported[previous]; present {
			t.Error("the previous unfinished uploads warning is still active")
		}
		if len(f.progress.Statuses) != 0 {
			t.Errorf("status writes = %d, want 0", len(f.progress.Statuses))
		}
	})

	t.Run("unfinished uploads raise a retry warning", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		previous := healthkey.Create(keyStorageFull, "vault-1")
		f.health.Reported[previous] = health.Item{Key: previous}
		f.commit.Err = transfer.ErrUploadReservationsFull
		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatal(err)
		}
		item := f.health.Reported[healthkey.Create(keyUploadReservationsFull, "vault-1")]
		if item.Text != "health.uploadsUnfinished" {
			t.Errorf("warning = %q", item.Text)
		}
		if _, present := f.health.Reported[previous]; present {
			t.Error("the previous storage-full warning is still active")
		}
	})

	t.Run("write not allowed raises subscription warning and returns nil", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.Err = transfer.ErrWriteNotAllowed

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if _, ok := f.health.Reported[subscriptiondomain.WarningKey]; !ok || len(f.health.Reported) != 1 {
			t.Errorf("reported health items = %+v, want only the subscription warning", f.health.Reported)
		}
	})

	t.Run("restricted account raises the refusal warning and returns the refusal", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.Err = transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil}

		if err := f.use.run(t.Context(), f.p); err == nil {
			t.Fatal("run() err = nil, want the refusal")
		}
		item, ok := f.health.Reported["writes-refused"]
		if !ok || item.Text != "health.writesRefused" || item.Detail != "health.writeToSupportReason" || item.Params["reason"] != "abuse_review" {
			t.Errorf("warning = %+v (present %v), want the refusal text and the reason code in the params", item, ok)
		}
		if _, ok := f.health.Reported[subscriptiondomain.WarningKey]; ok {
			t.Error("the subscription warning is raised, want only the refusal")
		}
	})

	t.Run("blob not ready returns nil without warning", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.Err = transfer.BlobNotReadyError{Index: 0}

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.health.Reported) != 0 {
			t.Errorf("reported health items = %d, want 0", len(f.health.Reported))
		}
	})

	t.Run("unsettled push error is returned", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("network down")
		f.scan.Err = wantErr

		err := f.use.run(t.Context(), f.p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
	})
}

// fixturePass skips the lock of the vault.
type fixturePass struct{ f *passFixture }

func (p fixturePass) Execute(ctx context.Context, _ domain.VaultID) error {
	return p.f.use.run(ctx, p.f.p)
}

func (p fixturePass) Pull(ctx context.Context, _ domain.VaultID) error {
	return p.f.use.pullOnly(ctx, p.f.p)
}

// subscriptionAnswer is what the server answers to a read of the subscription.
type subscriptionAnswer struct {
	phase subscriptiondomain.Phase
	err   error
}

func (a subscriptionAnswer) GetSubscription(context.Context) (subscriptiondomain.State, error) {
	return subscriptiondomain.State{Phase: a.phase}, a.err
}

func TestPassVault_ClearsTheSubscriptionWarningOnlyWhenTheReadFindsTheSubscriptionActive(t *testing.T) {
	for _, one := range []struct {
		name       string
		answer     subscriptionAnswer
		wantRaised bool
	}{
		{name: "ended", answer: subscriptionAnswer{phase: subscriptiondomain.PhaseReadOnly}, wantRaised: true},
		{name: "a failed read", answer: subscriptionAnswer{err: errors.New("the server failed")}, wantRaised: true},
		{name: "active", answer: subscriptionAnswer{phase: subscriptiondomain.PhaseActive}},
	} {
		f := newPassFixture(t)
		reports := besthealth.New(f.health, func(string, error) {})
		if err := reports.Report(t.Context(), health.Item{Key: subscriptiondomain.WarningKey, Severity: health.Error, Text: "Subscription ended"}); err != nil {
			t.Fatal(err)
		}
		passes := round.NewRound(round.Deps{
			Pass: fixturePass{f: f}, Host: &syncvaulttest.LoopHost{}, Links: f.state, Health: reports,
			Warn:     subscription.NewWarn(subscription.WarnDeps{Subscriptions: one.answer, Health: reports, AccountPluginID: accountprotocol.AccountPluginID}),
			Describe: func(err error) (string, map[string]string) { return err.Error(), nil }, Report: func(context.Context, domain.VaultID, error) {},
		})

		outcome, err := passes.PassVault(t.Context(), domain.Vault{ID: "vault-1", Name: "Notes"}, true, true)
		if err != nil {
			t.Fatal(err)
		}

		if len(f.progress.Statuses) != 1 {
			t.Fatalf("%s: outcome %+v with %d status writes, want a pass that ended well", one.name, outcome, len(f.progress.Statuses))
		}
		if _, isRaised := f.health.Reported[subscriptiondomain.WarningKey]; isRaised != one.wantRaised {
			t.Errorf("%s: subscription warning raised %v, want %v", one.name, isRaised, one.wantRaised)
		}
		if isCleared := slices.Contains(f.health.Cleared, subscriptiondomain.WarningKey); isCleared == one.wantRaised {
			t.Errorf("%s: subscription warning cleared %v, want %v", one.name, isCleared, !one.wantRaised)
		}
	}
}

func TestPassRun_KeepsTheSubscriptionWarningWhenThePassEndsWell(t *testing.T) {
	f := newPassFixture(t)

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}

	if slices.Contains(f.health.Cleared, subscriptiondomain.WarningKey) {
		t.Errorf("cleared = %v, want the subscription warning left to the read of the subscription", f.health.Cleared)
	}
}

func TestPullOnly_KeepsTheTimeOfTheLastSentPassWhileAChangeIsLeftToSend(t *testing.T) {
	for _, one := range []struct {
		name string
		add  func(f *passFixture)
	}{
		{name: "an edit", add: func(f *passFixture) { f.scan.Changes = []transfer.Change{{Path: "Recipes.md", Size: 4}} }},
		{name: "a removal", add: func(f *passFixture) {
			f.detect.Scan.Removals = []transfer.FileRecord{{FileID: []byte{1}, Path: "Recipes.md"}}
		}},
	} {
		t.Run(one.name, func(t *testing.T) {
			f := newPassFixture(t)
			sentAt := f.clock.Time.Add(-time.Hour)
			f.progress.Statuses = []ports.Status{{LastSyncedAt: sentAt}}
			one.add(f)

			err := f.use.pullOnly(t.Context(), f.p)

			if !errors.Is(err, subscriptiondomain.ErrWritesRefused) {
				t.Fatalf("pullOnly() err = %v, want ErrWritesRefused", err)
			}
			if len(f.pull.Calls) != 1 || len(f.commit.Inputs) != 0 {
				t.Errorf("pulls = %d, commits = %d, want one pull and nothing sent", len(f.pull.Calls), len(f.commit.Inputs))
			}
			if got := f.progress.Statuses; len(got) != 2 || !got[1].LastSyncedAt.Equal(sentAt) {
				t.Errorf("statuses = %+v, want the time %v kept", got, sentAt)
			}
			if len(f.scan.Inputs) != 1 || !f.scan.Inputs[0].IsSettlingListed {
				t.Errorf("scans = %+v, want one that lists the changes younger than their delay", f.scan.Inputs)
			}
		})
	}
}

func TestPassRun_KeepsTheTimeAndTheClashWarningOfTheLastSentPassWhenTheServerRefusesTheWrites(t *testing.T) {
	f := newPassFixture(t)
	sentAt := f.clock.Time.Add(-time.Hour)
	f.progress.Statuses = []ports.Status{{LastSyncedAt: sentAt}}
	clash := healthkey.Create(keyCaseClash, "vault-1")
	f.health.Reported[clash] = health.Item{Key: clash}
	f.scan.Changes = []transfer.Change{{Path: "Recipes.md", Size: 4}}
	f.addSmallFile("Recipes.md", []byte("soup"))
	f.commit.Err = transfer.AccountRestrictedError{ReasonCode: "abuse_review", Cause: nil}

	if err := f.use.run(t.Context(), f.p); !errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		t.Fatalf("run() err = %v, want ErrWritesRefused", err)
	}

	if got := f.progress.Statuses; len(got) != 2 || !got[1].LastSyncedAt.Equal(sentAt) {
		t.Errorf("statuses = %+v, want the time %v kept", got, sentAt)
	}
	if _, isRaised := f.health.Reported[clash]; !isRaised {
		t.Error("the warning of the clash is cleared by a pass whose writes were refused")
	}
}

func TestPullOnly_EndsWellWhenNothingIsLeftToSend(t *testing.T) {
	f := newPassFixture(t)

	if err := f.use.pullOnly(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}

	if got := f.progress.Statuses; len(got) != 1 || !got[0].LastSyncedAt.Equal(f.clock.Time) {
		t.Errorf("statuses = %+v, want one at the time of the pass", got)
	}
}

func TestPassRunSecondPullAndFinish(t *testing.T) {
	t.Run("no work skips second pull and writes status", func(t *testing.T) {
		f := newPassFixture(t)
		f.pull.Result = restore.PullResult{
			Verdict:    restore.Same,
			Conflicts:  []string{"c1.md"},
			Resolved:   []string{"r1.md", "r2.md"},
			Unverified: 3,
		}

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.Calls) != 1 {
			t.Fatalf("pull calls = %d, want 1", len(f.pull.Calls))
		}
		if slices.Contains(f.health.Cleared, subscriptiondomain.RefusedKey) {
			t.Error("the warning of the refused writes was cleared by a pass that sent nothing")
		}
		if len(f.progress.Statuses) != 1 {
			t.Fatalf("status writes = %d, want 1", len(f.progress.Statuses))
		}
		got := f.progress.Statuses[0]
		if !got.LastSyncedAt.Equal(f.clock.Time) {
			t.Errorf("LastSyncedAt = %v, want %v", got.LastSyncedAt, f.clock.Time)
		}
		if got.ConflictCount != 3 {
			t.Errorf("ConflictCount = %d, want 3 (1 conflict + 2 resolved)", got.ConflictCount)
		}
		if _, ok := f.health.Reported[healthkey.Create(keyConflicts, "vault-1")]; !ok {
			t.Errorf("missing conflicts health item")
		}
		if _, ok := f.health.Reported[healthkey.Create(keyUnverified, "vault-1")]; !ok {
			t.Errorf("missing unverified health item")
		}
	})

	t.Run("sent work triggers second pull and accumulates resolved count", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.Outcomes = []ports.CommitOutcome{{
			Path:   "a.md",
			Status: transfer.Committed,
			Record: transfer.FileRecord{FileID: []byte{1}, Path: "a.md", BaseHash: note.Hash([]byte("hi"))},
		}}
		f.pull.Answer = func(call int, _ ports.PullInput) (restore.PullResult, error) {
			if call == 1 {
				return restore.PullResult{Verdict: restore.Same, Resolved: []string{"r1.md"}}, nil
			}
			return restore.PullResult{Verdict: restore.Same, Conflicts: []string{"c2.md"}, Resolved: []string{"r2.md"}}, nil
		}

		if err := f.use.run(t.Context(), f.p); err != nil {
			t.Fatalf("run() err = %v, want nil", err)
		}
		if len(f.pull.Calls) != 2 {
			t.Fatalf("pull calls = %d, want 2", len(f.pull.Calls))
		}
		if !slices.Contains(f.health.Cleared, subscriptiondomain.RefusedKey) {
			t.Error("the warning of the refused writes stays after the server accepted a write")
		}
		if f.progress.Statuses[0].ConflictCount != 3 {
			t.Errorf("ConflictCount = %d, want 3 (1 conflict + 2 accumulated resolved)", f.progress.Statuses[0].ConflictCount)
		}
	})

	t.Run("second pull error stops before finish", func(t *testing.T) {
		f := newPassFixture(t)
		f.scan.Changes = []transfer.Change{{Path: "a.md", Size: 2}}
		f.addSmallFile("a.md", []byte("hi"))
		f.commit.Outcomes = []ports.CommitOutcome{{Path: "a.md", Status: transfer.Committed}}
		wantErr := errors.New("second pull failed")
		f.pull.Answer = func(call int, _ ports.PullInput) (restore.PullResult, error) {
			if call == 2 {
				return restore.PullResult{}, wantErr
			}
			return restore.PullResult{Verdict: restore.Same}, nil
		}

		err := f.use.run(t.Context(), f.p)
		if !errors.Is(err, wantErr) {
			t.Fatalf("run() err = %v, want %v", err, wantErr)
		}
		if len(f.progress.Statuses) != 0 {
			t.Errorf("status writes = %d, want 0", len(f.progress.Statuses))
		}
	})

	t.Run("finish propagates health and status errors", func(t *testing.T) {
		f := newPassFixture(t)
		wantErr := errors.New("health failed")
		f.health.ClearErr = wantErr
		if err := f.use.writeStatus(t.Context(), f.p, f.clock.Time, true); !errors.Is(err, wantErr) {
			t.Fatalf("finish() err = %v, want %v", err, wantErr)
		}
		if len(f.progress.Statuses) != 0 {
			t.Errorf("status written despite health error")
		}

		f2 := newPassFixture(t)
		statusErr := errors.New("status write failed")
		f2.progress.WriteErr = statusErr
		if err := f2.use.writeStatus(t.Context(), f2.p, f2.clock.Time, true); !errors.Is(err, statusErr) {
			t.Fatalf("finish() err = %v, want %v", err, statusErr)
		}
	})
}

func TestPassRun_WarnsOfTheNamesTheServerRefusedAsAClash(t *testing.T) {
	f := newPassFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "report.md", Size: 2}}
	f.addSmallFile("report.md", []byte("hi"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "report.md", Status: transfer.CaseClash}}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}
	if _, isRaised := f.health.Reported[healthkey.Create(keyCaseClash, "vault-1")]; !isRaised {
		t.Errorf("reported health items = %+v, want the warning of the clash", f.health.Reported)
	}
}

func TestPassRun_WarnsOfAFileTheRestoreCouldNotBringBack(t *testing.T) {
	f := newPassFixture(t)
	fileID, headRev := []byte("guide"), []byte("rev-1")
	f.state.Records = []transfer.FileRecord{{FileID: fileID, Path: "Guide.pdf", HeadRev: headRev}}
	f.unrestored.Files = []restore.UnrestoredFile{{
		FileID: fileID, Path: "Guide.pdf", HeadRev: headRev, RecordedAt: f.clock.Time.Add(-restore.UnrestoredWait).Unix(),
	}}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}
	if item := f.health.Reported[healthkey.Create(restore.UnrestoredKey, "vault-1")]; item.Detail != "Guide.pdf" {
		t.Errorf("item = %+v, want the warning that names Guide.pdf", item)
	}
}

func TestPassRun_PullsAgainAfterTheServerRefusedATakenPath(t *testing.T) {
	f := newPassFixture(t)
	f.scan.Changes = []transfer.Change{{Path: "Daily.md", Size: 4}}
	f.addSmallFile("Daily.md", []byte("rice"))
	f.commit.Outcomes = []ports.CommitOutcome{{Path: "Daily.md", Status: transfer.PathTaken}}

	if err := f.use.run(t.Context(), f.p); err != nil {
		t.Fatal(err)
	}
	if len(f.pull.Calls) != 2 {
		t.Errorf("pull calls = %d, want a second one that gets the note at the taken path", len(f.pull.Calls))
	}
}
