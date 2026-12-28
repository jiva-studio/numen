package apply_test

import (
	"encoding/hex"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/pull/report"
)

// maxVersionStep is the most a version may rise above the known version of its file.
const maxVersionStep = 1 << 24

func applyPage(t *testing.T, w *pulltest.World, page ...*note.StoredRevision) error {
	t.Helper()
	return w.NewApplier().ApplyPage(t.Context(), page)
}

func TestApplyPage_SkipsAFileTheHostRefusesAndGoesOn(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev1, _ := w.MakeRevision(t, 5, pulltest.MakeFileID(1), 1, "bad.md", []byte("one"))
	rev2, _ := w.MakeRevision(t, 6, pulltest.MakeFileID(2), 1, "good.md", []byte("two"))
	w.Files.CreateErr = errors.New("permission denied")

	if err := applyPage(t, w, rev1, rev2); err != nil {
		t.Fatalf("ApplyPage() err = %v, want nil", err)
	}
	if got := w.ReadUnsaved(t); !slices.Equal(got, []string{"bad.md", "good.md"}) {
		t.Errorf("unsaved = %v, want [bad.md good.md]", got)
	}
	if !w.Retries.IsWaiting(pulltest.Vault, rev1.Revision.FileID, rev1.ID, w.Clock.Time) {
		t.Errorf("the refused file does not wait for its retry")
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 4 {
		t.Errorf("hold = (%d, %v), want (4, true)", at, isHeld)
	}
}

func TestApplyPage_DefersMissingAndDamagedBlobs(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev1, _ := w.MakeRevision(t, 8, pulltest.MakeFileID(1), 1, "missing.md", []byte("one"))
	delete(w.Blobs.Bodies, string(rev1.Revision.BlobID))
	rev2, _ := w.MakeRevision(t, 9, pulltest.MakeFileID(2), 1, "corrupt.md", []byte("two"))
	w.Blobs.Bodies[string(rev2.Revision.BlobID)] = []byte("tampered")

	if err := applyPage(t, w, rev1, rev2); err != nil {
		t.Fatalf("ApplyPage() err = %v, want nil", err)
	}
	if err := w.Report.ReportFailures(t.Context()); err != nil {
		t.Fatal(err)
	}
	item := w.Health.Reported[healthkey.Create(report.KeyDownloadFailed, string(pulltest.Vault))]
	if item.Detail != "missing.md, corrupt.md" {
		t.Fatalf("item = %+v, want both files named", item)
	}
	if len(w.Health.Warned) != 2 || !errors.Is(w.Health.Warned[0], note.ErrNoBlob) || !errors.Is(w.Health.Warned[1], note.ErrCorruptBlob) {
		t.Errorf("logged %v, want why each file was not downloaded", w.Health.Warned)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 7 {
		t.Errorf("hold = (%d, %v), want (7, true)", at, isHeld)
	}
}

func TestApplyPage_FailsWhenTheFailuresAreAtTheLimit(t *testing.T) {
	w := pulltest.NewWorld(t)
	for range 100_000 {
		if err := w.Report.AddFailure("missing.md", note.ErrNoBlob); err != nil {
			t.Fatal(err)
		}
	}
	rev, _ := w.MakeRevision(t, 8, pulltest.MakeFileID(1), 1, "missing.md", []byte("one"))
	delete(w.Blobs.Bodies, string(rev.Revision.BlobID))

	if err := applyPage(t, w, rev); !errors.Is(err, note.ErrTooManyPages) {
		t.Fatalf("ApplyPage() err = %v, want ErrTooManyPages", err)
	}
}

func TestApplyPage_StopsOnAnyOtherError(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 8, pulltest.MakeFileID(1), 1, "err.md", []byte("one"))
	wantErr := errors.New("stat fatal")
	w.Files.StatErr["err.md"] = wantErr

	if err := applyPage(t, w, rev); !errors.Is(err, wantErr) {
		t.Fatalf("ApplyPage() err = %v, want %v", err, wantErr)
	}
}

func TestApplyPage_SkipsTheHeadOfThisDevice(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, _ := w.MakeRevision(t, 2, fileID, 1, "a.md", []byte("hello"))
	w.SetRecords(transfer.FileRecord{FileID: fileID, HeadRev: rev.ID, Version: 1, Path: "a.md"})

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if len(w.Files.Created) != 0 {
		t.Errorf("created = %d, want 0", len(w.Files.Created))
	}
	if got := w.ReadRollback(t); got != "" {
		t.Errorf("rollback = %q, want none", got)
	}
}

func TestApplyPage_DefersAVersionJumpOfALiveAndARemovedFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	live, _ := w.MakeRevision(t, 10, pulltest.MakeFileID(1), maxVersionStep+2, "jump.md", []byte("x"))
	delID := pulltest.MakeFileID(2)
	removed := w.MakeRemoval(11, delID, maxVersionStep+2)

	if err := applyPage(t, w, live, removed); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadJumps(t); !slices.Equal(got, []string{"jump.md", hex.EncodeToString(delID)}) {
		t.Errorf("jumped = %v", got)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 9 {
		t.Errorf("hold = (%d, %v), want (9, true)", at, isHeld)
	}
}

func TestApplyPage_AppliesTheNextVersionOfARemovedFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(1)
	w.Link.AddRetired(vaultlink.CreateRetiredFile(id, 2, w.Clock.Time))
	rev, _ := w.MakeRevision(t, 5, id, 3, "Plan.md", []byte("coffee"))

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}

	if got := string(w.Files.Created["Plan.md"]); got != "coffee" {
		t.Errorf("created = %q, want coffee", got)
	}
	if jumps := w.ReadJumps(t); len(jumps) != 0 {
		t.Errorf("jumped = %v, want none", jumps)
	}
}

func TestApplyPage_RetiresAnUnknownFileAtTheVersionOfItsRemoval(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(1)

	if err := applyPage(t, w, w.MakeRemoval(4, id, 2)); err != nil {
		t.Fatal(err)
	}

	if got := w.Link.GetFloor(id); got != 2 || len(w.Transfers.Removals) != 0 {
		t.Errorf("floor = %d, removals = %+v, want 2 and none", got, w.Transfers.Removals)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); isHeld {
		t.Errorf("hold = %d, want the position to move on", at)
	}
}

func TestApplyPage_DefersARevisionWhoseMetadataDoesNotOpenWithTheKey(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 7, pulltest.MakeFileID(1), 1, "Plan.md", []byte("tea"))
	w.VaultKey = pulltest.MakeKey(0x44)
	w.Build()

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}

	if got := w.Progress.GetResult().Unverified; got != 1 || len(w.Files.Created) != 0 {
		t.Errorf("unverified = %d, created = %v, want 1 and none", got, w.Files.Created)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 6 {
		t.Errorf("hold = (%d, %v), want (6, true)", at, isHeld)
	}
}

func TestApplyPage_ReportsAnOlderVersionOfALiveFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(1)
	w.SetRecords(transfer.FileRecord{FileID: id, HeadRev: []byte{9}, Version: 5, Path: "old.md"})
	rev, _ := w.MakeRevision(t, 2, id, 5, "old.md", []byte("old"))

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadRollback(t); got != "old.md" {
		t.Errorf("rollback = %q, want old.md", got)
	}
	if len(w.Files.Created) != 0 {
		t.Errorf("created = %q, want the older text not written", w.Files.Created)
	}
}

func TestApplyPage_ReportsAnOlderRevisionOfARemovedFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(1)
	w.Link.AddRetired(vaultlink.CreateRetiredFile(id, 2, w.Clock.Time))
	rev, _ := w.MakeRevision(t, 5, id, 1, "Draft.md", []byte("draft"))

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadRollback(t); got != "Draft.md" || len(w.Files.Created) != 0 {
		t.Errorf("rollback = %q, created = %q, want Draft.md reported and not written", got, w.Files.Created)
	}
}

func TestApplyPage_ReportsAnOlderRemovalOfAKnownFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(2)
	w.SetRecords(transfer.FileRecord{FileID: id, HeadRev: []byte{8}, Version: 4, Path: "del.md"})

	if err := applyPage(t, w, w.MakeRemoval(3, id, 3)); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadRollback(t); got != hex.EncodeToString(id) {
		t.Errorf("rollback = %q, want the file id", got)
	}
	if _, isKnown := w.Records.Get(id); !isKnown {
		t.Error("the older removal dropped the record of the file")
	}
}

func TestApplyPage_IgnoresAnOlderRemovalOfAnUnknownFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(3)
	w.Link.AddRetired(vaultlink.CreateRetiredFile(id, 5, w.Clock.Time))

	if err := applyPage(t, w, w.MakeRemoval(4, id, 3)); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadRollback(t); got != "" {
		t.Errorf("rollback = %q, want none", got)
	}
}

func TestApplyPage_KeepsAFileWaitingForItsRetryUnsaved(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 3, pulltest.MakeFileID(1), 1, "wait.md", []byte("ok"))
	w.Retries.Fail(pulltest.Vault, rev.Revision.FileID, rev.ID, w.Clock.Time)

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if got := w.ReadUnsaved(t); !slices.Equal(got, []string{"wait.md"}) || len(w.Files.Created) != 0 {
		t.Errorf("unsaved = %v created = %d, want the file kept unsaved", got, len(w.Files.Created))
	}

	w.Clock.Time = w.Clock.Time.Add(2 * time.Minute)
	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if _, isCreated := w.Files.Created["wait.md"]; !isCreated {
		t.Errorf("wait.md was not created after its wait")
	}
	if w.Retries.IsWaiting(pulltest.Vault, rev.Revision.FileID, rev.ID, w.Clock.Time.Add(-time.Hour)) {
		t.Errorf("the wait was not forgotten after the file was written")
	}
}

func TestApplyPage_CountsAnEmptyRevisionUnverifiedAndMovesOn(t *testing.T) {
	w := pulltest.NewWorld(t)

	if err := applyPage(t, w, nil, &note.StoredRevision{Seq: 4}); err != nil {
		t.Fatal(err)
	}
	if got := w.Progress.GetResult().Unverified; got != 2 {
		t.Errorf("unverified = %d, want 2", got)
	}
	if _, isHeld := pulltest.GetHold(w.Progress); isHeld {
		t.Errorf("an empty revision is held")
	}
}

func TestApplyPage_DefersARevisionOfAnUnknownEpochOrShare(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, _ := w.MakeRevision(t, 7, pulltest.MakeFileID(1), 1, "e.md", []byte("x"))
	rev.Revision.Epoch = 99

	if err := applyPage(t, w, rev); err != nil {
		t.Fatal(err)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 6 || w.Progress.GetResult().Unverified != 1 {
		t.Errorf("hold = (%d, %v) unverified = %d, want (6, true) 1", at, isHeld, w.Progress.GetResult().Unverified)
	}

	w = pulltest.NewWorld(t)
	w.Input.Shares = []share.Root{}
	w.Build()
	shared, _ := w.MakeRevision(t, 5, pulltest.MakeFileID(2), 1, "s.md", []byte("x"))
	shared.Revision.ShareRootID = pulltest.MakeFileID(0x99)
	if err := applyPage(t, w, shared); err != nil {
		t.Fatal(err)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 4 {
		t.Errorf("hold of an unknown share = (%d, %v), want (4, true)", at, isHeld)
	}
}

func TestApplyPage_SendsARemovalToTheQueue(t *testing.T) {
	w := pulltest.NewWorld(t)
	id := pulltest.MakeFileID(1)
	w.SetRecords(transfer.FileRecord{FileID: id, Path: "gone.md", BaseHash: "h1", HeadRev: []byte{1}, Version: 1})

	if err := applyPage(t, w, w.MakeRemoval(4, id, 2)); err != nil {
		t.Fatal(err)
	}
	if _, isKnown := w.Records.Get(id); isKnown {
		t.Errorf("the record of a file missing here was kept")
	}
	if got := w.Link.GetFloor(id); got != 2 {
		t.Errorf("floor = %d, want 2", got)
	}
}

func TestApplyPage_FetchesTheFilesOfAPageSeveralAtOnceAndWritesThemInOrder(t *testing.T) {
	w := pulltest.NewWorld(t)
	var page []*note.StoredRevision
	var names []string
	for i := range 8 {
		name := "lecture-" + string(rune('a'+i)) + ".md"
		rev, _ := w.MakeRevision(t, uint64(i+1), pulltest.MakeFileID(byte(i+1)), 1, name, []byte("notes of "+name))
		page, names = append(page, rev), append(names, name)
	}
	w.Blobs.Gather = 8

	if err := applyPage(t, w, page...); err != nil {
		t.Fatalf("ApplyPage() err = %v, want nil", err)
	}
	if w.Blobs.MostAtOnce != 8 {
		t.Errorf("most files on their way at once = %d, want 8", w.Blobs.MostAtOnce)
	}
	if got := w.Progress.GetResult().Applied; !slices.Equal(got, names) {
		t.Errorf("applied = %v, want %v", got, names)
	}
	if len(w.Blobs.Located) != 1 || len(w.Blobs.Located[0]) != 8 {
		t.Errorf("address requests = %d, want one for the 8 files of the page", len(w.Blobs.Located))
	}
}
