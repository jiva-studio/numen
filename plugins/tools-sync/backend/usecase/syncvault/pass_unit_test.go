package syncvault

import (
	"errors"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// The keys of the warnings of a vault the steps of a pass raise.
const (
	keyWentBack               = "restore-went-back"
	keyConflicts              = "conflicts"
	keyUnverified             = "unverified-changes"
	keyUploadReservationsFull = "unfinished-uploads"
	keyStorageFull            = "storage-full"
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
		if item.Text != "Too many uploads are unfinished. Try again later." {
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
		if _, ok := f.health.Reported[subscriptiondomain.WarningKey]; !ok {
			t.Errorf("missing subscription warning")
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
		if !ok || !strings.HasPrefix(item.Text, "Your changes cannot be sent: ") || !strings.Contains(item.Detail, "abuse_review") {
			t.Errorf("warning = %+v (present %v), want the refusal text and the reason code in the detail", item, ok)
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

