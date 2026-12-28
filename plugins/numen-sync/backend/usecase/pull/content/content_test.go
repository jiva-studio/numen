package content_test

import (
	"bytes"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func TestApply_AdoptsAFileWithTheContentOfTheHead(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 1, fileID, 1, "same.md", []byte("same"))
	w.Files.Stats["same.md"] = domain.FileStat{Path: "same.md", Size: meta.Size, Hash: meta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
		t.Fatalf("Apply(adopt) err = %v", err)
	}
	if len(w.Files.Created) != 0 || len(w.Files.Written) != 0 {
		t.Errorf("adopt wrote files")
	}
	if rec, ok := w.Records.Get(fileID); !ok || rec.BaseHash != meta.Hash {
		t.Errorf("record = (%+v, %v)", rec, ok)
	}
}

func TestApply_ListsAHeavyFileWithoutDownloadingIt(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.LazyHeavy = true
	w.Build()
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "doc.pdf", []byte("pdfdata"))
	meta.Kind = note.KindBinary

	if err := w.NewContent().Apply(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
		t.Fatalf("Apply(lazy) err = %v", err)
	}
	if len(w.Absent.Put) != 1 || w.Absent.Put[0].Path != "doc.pdf" {
		t.Errorf("listed = %+v, want [doc.pdf]", w.Absent.Put)
	}
	if len(w.Downloads.Inputs) != 0 {
		t.Errorf("downloader called for a listed file")
	}
}

func TestApply_SendsANewHeadAtThePathOfAnotherTextToTheResolver(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Daily.md", []byte("tea"))
	w.Files.Stats["Daily.md"] = domain.FileStat{Path: "Daily.md", Size: 4, Hash: note.Hash([]byte("rice"))}
	w.Conflicts.Outcome.Applied, w.Conflicts.Outcome.Copy = []string{"Daily.md"}, "Daily (conflict).md"

	if err := w.NewContent().Apply(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 1 || len(w.Files.Written) != 0 {
		t.Errorf("conflicts = %d, written = %v, want the resolver to settle it and the local text not overwritten", len(w.Conflicts.Inputs), w.Files.Written)
	}
}

func TestApply_SendsAConflictToTheResolver(t *testing.T) {
	w := pulltest.NewWorld(t)
	fileID := pulltest.MakeFileID(1)
	rev, meta := w.MakeRevision(t, 2, fileID, 2, "c.md", []byte("remote"))
	w.Files.Stats["c.md"] = domain.FileStat{Path: "c.md", Size: 5, Hash: note.Hash([]byte("local"))}
	rec := transfer.FileRecord{FileID: fileID, Path: "c.md", BaseHash: note.Hash([]byte("base")), Version: 1}
	w.SetRecords(rec)
	w.Conflicts.Outcome.Applied, w.Conflicts.Outcome.Copy = []string{"c.md"}, "c (conflict).md"

	if err := w.NewContent().Apply(t.Context(), rev, meta, rec, true); err != nil {
		t.Fatalf("Apply(conflict) err = %v", err)
	}
	if len(w.Conflicts.Inputs) != 1 || !slices.Equal(w.Progress.GetResult().Resolved, []string{"c.md"}) {
		t.Errorf("conflicts = %d resolved = %v", len(w.Conflicts.Inputs), w.Progress.GetResult().Resolved)
	}
}

// movedFile is a world that holds a file whose head names another path than its record: the world, the head, its
// meta and the record.
type movedFile struct {
	world  *pulltest.World
	rev    *note.StoredRevision
	meta   note.Meta
	record transfer.FileRecord
}

func makeMovedFile(t *testing.T, seq uint64, path string) movedFile {
	t.Helper()
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, seq, pulltest.MakeFileID(1), 2, path, []byte("body"))
	record := pulltest.MakeRecord(rev, meta, "old.md", 1)
	w.SetRecords(record)
	return movedFile{world: w, rev: rev, meta: meta, record: record}
}

func TestApply_AdoptsAMoveTheVaultAlreadyHas(t *testing.T) {
	moved := makeMovedFile(t, 4, "new.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	w.Files.Stats["new.md"] = domain.FileStat{Path: "new.md", Hash: meta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 0 || len(w.Progress.GetResult().Applied) != 0 {
		t.Errorf("moves = %+v applied = %v, want none", w.Transfers.Moves, w.Progress.GetResult().Applied)
	}
	if got, isKnown := w.Records.Get(record.FileID); !isKnown || got.Path != "new.md" || got.Version != 2 {
		t.Errorf("record = %+v (known=%v), want Path=new.md Version=2", got, isKnown)
	}
}

func TestApply_DownloadsAMovedFileMissingHere(t *testing.T) {
	moved := makeMovedFile(t, 4, "new.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 0 || string(w.Files.Created["new.md"]) != "body" {
		t.Errorf("moves = %+v created = %q", w.Transfers.Moves, w.Files.Created["new.md"])
	}
}

func TestApply_ReturnsTheErrorOfReadingTheMovedFile(t *testing.T) {
	moved := makeMovedFile(t, 4, "new.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	statErr := errors.New("disk read error")
	w.Files.StatErr["old.md"] = statErr

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, statErr) {
		t.Fatalf("Apply() = %v, want %v", err, statErr)
	}
}

func TestApply_MovesTheLocalFileOverItsStat(t *testing.T) {
	moved := makeMovedFile(t, 7, "New.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	oldStat := domain.FileStat{Path: "old.md", Size: meta.Size, Hash: meta.Hash}
	w.Files.Stats["old.md"] = oldStat

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 1 {
		t.Fatalf("moves = %d, want 1", len(w.Transfers.Moves))
	}
	call := w.Transfers.Moves[0]
	if call.From != "old.md" || call.To != "New.md" || call.Baseline == nil || *call.Baseline != oldStat {
		t.Errorf("move = %+v, want old.md to New.md over %+v", call, oldStat)
	}
	if !slices.Equal(w.Progress.GetResult().Applied, []string{"New.md"}) {
		t.Errorf("applied = %v, want [New.md]", w.Progress.GetResult().Applied)
	}
	if got, isKnown := w.Records.Get(record.FileID); !isKnown || got.Path != "New.md" || got.Version != 2 {
		t.Errorf("record = %+v (known=%v), want Path=New.md Version=2", got, isKnown)
	}
}

func TestApply_MovesAFileEditedHereToItsNewNameWithTheEdit(t *testing.T) {
	moved := makeMovedFile(t, 7, "new.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	edited := domain.FileStat{Path: "old.md", Size: 6, Hash: note.Hash([]byte("edited"))}
	w.Files.Stats["old.md"] = edited

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if moves := w.Transfers.Moves; len(moves) != 1 || moves[0].To != "new.md" || moves[0].Baseline == nil || *moves[0].Baseline != edited {
		t.Errorf("moves = %+v, want old.md to new.md over the stat of the edit", moves)
	}
	if len(w.Files.Created) != 0 || len(w.Files.Written) != 0 || len(w.Conflicts.Inputs) != 0 || len(w.Transfers.Removals) != 0 {
		t.Errorf("created = %v written = %v conflicts = %d removals = %+v, want the edit moved and nothing written over it",
			w.Files.Created, w.Files.Written, len(w.Conflicts.Inputs), w.Transfers.Removals)
	}
	got, isKnown := w.Records.Get(record.FileID)
	if !isKnown || got.Path != "new.md" || got.BaseHash != meta.Hash || !bytes.Equal(got.HeadRev, rev.ID) {
		t.Errorf("record = %+v (known=%v), want new.md at the head with its content as the base, so the next push sends the edit", got, isKnown)
	}
}

func TestApply_MovesAListedFileWithoutABaseline(t *testing.T) {
	moved := makeMovedFile(t, 7, "dest.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	w.Files.StatErr["old.md"] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: "old.md", Hash: meta.Hash, Size: meta.Size}}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 1 || w.Transfers.Moves[0].Baseline != nil {
		t.Errorf("moves = %+v, want one without a baseline", w.Transfers.Moves)
	}
}

func TestApply_DefersAMoveTheHostRefuses(t *testing.T) {
	for _, moveErr := range []error{host.ErrStale, host.ErrAlreadyExists} {
		moved := makeMovedFile(t, 12, "new.md")
		w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
		w.Files.Stats["old.md"] = domain.FileStat{Path: "old.md", Size: meta.Size, Hash: meta.Hash}
		w.Transfers.MoveErr = moveErr

		if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
			t.Fatalf("Apply(%v) = %v, want nil", moveErr, err)
		}
		if !slices.Equal(w.Progress.GetResult().Conflicts, []string{"new.md"}) {
			t.Errorf("conflicts = %v, want [new.md]", w.Progress.GetResult().Conflicts)
		}
		if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 11 {
			t.Errorf("hold = (%d, %v), want (11, true)", at, isHeld)
		}
	}
}

func TestApply_ReturnsAnyOtherErrorOfTheMove(t *testing.T) {
	moved := makeMovedFile(t, 12, "new.md")
	w, rev, meta, record := moved.world, moved.rev, moved.meta, moved.record
	w.Files.Stats["old.md"] = domain.FileStat{Path: "old.md", Size: meta.Size, Hash: meta.Hash}
	ioErr := errors.New("rename failed")
	w.Transfers.MoveErr = ioErr

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, ioErr) {
		t.Fatalf("Apply() = %v, want %v", err, ioErr)
	}
}

func makeMoveOntoTakenPath(t *testing.T, oldHash string) movedFile {
	t.Helper()
	moved := makeMovedFile(t, 9, "taken.md")
	w, meta := moved.world, moved.meta
	if oldHash == "" {
		oldHash = meta.Hash
	}
	w.Files.Stats["old.md"] = domain.FileStat{Path: "old.md", Size: meta.Size, Hash: oldHash}
	w.Files.Stats["taken.md"] = domain.FileStat{Path: "taken.md", Size: 5, Hash: note.Hash([]byte("other"))}
	w.Conflicts.Outcome.Applied, w.Conflicts.Outcome.Copy = []string{"taken.md"}, "taken (conflict).md"
	return moved
}

func TestApply_SettlesATakenPathAndRemovesTheMovedFile(t *testing.T) {
	taken := makeMoveOntoTakenPath(t, "")
	w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 1 {
		t.Fatalf("resolver calls = %d, want 1", len(w.Conflicts.Inputs))
	}
	removals := w.Transfers.Removals
	if len(removals) != 1 || removals[0].Path != "old.md" || removals[0].Baseline == nil || *removals[0].Baseline != w.Files.Stats["old.md"] {
		t.Errorf("removals = %+v, want old.md over its stat", removals)
	}
}

func TestApply_KeepsTheMovedFileWhenTheConflictFails(t *testing.T) {
	taken := makeMoveOntoTakenPath(t, "")
	w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record
	writeErr := errors.New("store write failed")
	w.State.WriteRecordsErr = writeErr

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, writeErr) {
		t.Fatalf("Apply() = %v, want %v", err, writeErr)
	}
	if len(w.Transfers.Removals) != 0 {
		t.Errorf("removals = %+v, want none", w.Transfers.Removals)
	}
}

func TestApply_KeepsAMovedFileEditedHere(t *testing.T) {
	taken := makeMoveOntoTakenPath(t, note.Hash([]byte("edited")))
	w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Removals) != 0 {
		t.Errorf("removals = %+v, want none when the moved file changed", w.Transfers.Removals)
	}
}

func TestApply_KeepsTheMovedFileWhenTheConflictIsHeld(t *testing.T) {
	taken := makeMoveOntoTakenPath(t, "")
	w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record
	w.Conflicts.Err = errors.New("conflict unresolved")

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Removals) != 0 {
		t.Errorf("removals = %+v, want none when the record did not move", w.Transfers.Removals)
	}
}

func TestApply_IgnoresAMovedFileTheHostCannotRemove(t *testing.T) {
	for _, removeErr := range []error{host.ErrNotExist, host.ErrStale} {
		taken := makeMoveOntoTakenPath(t, "")
		w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record
		w.Transfers.RemoveErr = removeErr
		if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
			t.Fatalf("Apply(%v) = %v, want nil", removeErr, err)
		}
	}
	taken := makeMoveOntoTakenPath(t, "")
	w, rev, meta, record := taken.world, taken.rev, taken.meta, taken.record
	ioErr := errors.New("remove io failure")
	w.Transfers.RemoveErr = ioErr
	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, ioErr) {
		t.Fatalf("Apply(io) = %v, want %v", err, ioErr)
	}
}

func TestApply_AdoptsTheHeadOfAFileRemovedHereWhenOnlyItsMetadataChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 5, pulltest.MakeFileID(1), 2, "a.md", []byte("body"))
	record := pulltest.MakeRecord(rev, meta, "a.md", 1)
	w.SetRecords(record)
	w.Files.StatErr["a.md"] = host.ErrNotExist

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}

	got, isKnown := w.Records.Get(record.FileID)
	if len(w.Files.Created) != 0 || !isKnown || !bytes.Equal(got.HeadRev, rev.ID) || got.Version != 2 {
		t.Errorf("created = %v, record = %+v (known=%v), want the file not written and the record at the new head", w.Files.Created, got, isKnown)
	}
}

func TestApply_DownloadsAgainAFileRemovedHereWhenItsContentChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	old, oldMeta := w.MakeRevision(t, 5, pulltest.MakeFileID(1), 1, "a.md", []byte("old"))
	rev, meta := w.MakeRevision(t, 6, pulltest.MakeFileID(1), 2, "a.md", []byte("new"))
	record := pulltest.MakeRecord(old, oldMeta, "a.md", 1)
	w.SetRecords(record)
	w.Files.StatErr["a.md"] = host.ErrNotExist

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}

	if string(w.Files.Created["a.md"]) != "new" {
		t.Errorf("created = %q, want the new content", w.Files.Created["a.md"])
	}
}
