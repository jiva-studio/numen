package content_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func listRemovals(w *pulltest.World) []string {
	var paths []string
	for _, removal := range w.Transfers.Removals {
		paths = append(paths, removal.Path)
	}
	return paths
}

type headFixture struct {
	world  *pulltest.World
	rev    *note.StoredRevision
	meta   note.Meta
	record transfer.FileRecord
}

func sentPlan(t *testing.T) headFixture {
	t.Helper()
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Plan.md", []byte("plan v2"))
	rev.Revision.ParentID = []byte("old-head")
	record := transfer.FileRecord{
		FileID: rev.Revision.FileID, Path: "Plan.md", BaseHash: note.Hash([]byte("plan v1")), HeadRev: []byte("old-head"), BlobID: []byte{9},
		SentHash: meta.Hash, Version: 1,
	}
	w.SetRecords(record)
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Size: 7, Hash: note.Hash([]byte("plan v3"))}
	return headFixture{world: w, rev: rev, meta: meta, record: record}
}

func TestIsBodyNeeded_UsesTheSentHashAsTheBaseOfTheHeadThisDeviceSent(t *testing.T) {
	tests := []struct {
		name     string
		change   func(rev *note.StoredRevision, record *transfer.FileRecord)
		isKnown  bool
		isNeeded bool
	}{
		{name: "the head this device sent", change: func(*note.StoredRevision, *transfer.FileRecord) {}, isKnown: true, isNeeded: false},
		{name: "a record not known", change: func(*note.StoredRevision, *transfer.FileRecord) {}, isKnown: false, isNeeded: true},
		{name: "another hash sent", change: func(_ *note.StoredRevision, record *transfer.FileRecord) {
			record.SentHash = note.Hash([]byte("plan draft"))
		}, isKnown: true, isNeeded: true},
		{name: "a head over another parent", change: func(rev *note.StoredRevision, _ *transfer.FileRecord) {
			rev.Revision.ParentID = []byte("another head")
		}, isKnown: true, isNeeded: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := sentPlan(t)
			w, rev, meta, record := f.world, f.rev, f.meta, f.record
			tt.change(rev, &record)

			if isNeeded := w.NewContent().IsBodyNeeded(t.Context(), rev, meta, record, tt.isKnown); isNeeded != tt.isNeeded {
				t.Errorf("IsBodyNeeded = %v, want %v", isNeeded, tt.isNeeded)
			}
		})
	}
}

func TestApply_KeepsTheEditOfANoteThisDeviceSent(t *testing.T) {
	f := sentPlan(t)
	w, rev, meta, record := f.world, f.rev, f.meta, f.record

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 0 || len(w.Files.Written) != 0 {
		t.Errorf("conflicts = %d, written = %v, want the edit kept", len(w.Conflicts.Inputs), w.Files.Written)
	}
}

func TestApply_DownloadsTheHeadOverANoteUnchangedHere(t *testing.T) {
	w := pulltest.NewWorld(t)
	old, oldMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("plan v1"))
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Plan.md", []byte("plan v2"))
	record := pulltest.MakeRecord(old, oldMeta, "Plan.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Size: 7, Hash: oldMeta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 0 || string(w.Files.Written["Plan.md"]) != "plan v2" {
		t.Errorf("conflicts = %d, written = %q, want plan v2 written", len(w.Conflicts.Inputs), w.Files.Written["Plan.md"])
	}
}

func TestApply_AdoptsTheHeadWithoutTheResolver(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("plan"))
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Size: meta.Size, Hash: meta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, transfer.FileRecord{}, false); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 0 {
		t.Errorf("conflicts = %d, want none", len(w.Conflicts.Inputs))
	}
}

func TestIsBodyNeeded_ReportsTheHeadsWhoseBodyIsDownloaded(t *testing.T) {
	tests := []struct {
		name     string
		isKnown  bool
		blobID   []byte
		statErr  error
		isNeeded bool
	}{
		{name: "a note that cannot be read", isKnown: true, statErr: errors.New("permission denied"), isNeeded: false},
		{name: "a known note whose metadata changed", isKnown: true, isNeeded: false},
		{name: "a note not known", isKnown: false, isNeeded: true},
		{name: "a known note whose content changed", isKnown: true, blobID: []byte{9}, isNeeded: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := pulltest.NewWorld(t)
			rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Plan.md", []byte("plan"))
			record := pulltest.MakeRecord(rev, meta, "Plan.md", 1)
			if tt.blobID != nil {
				record.BlobID = tt.blobID
			}
			if tt.statErr != nil {
				w.Files.StatErr["Plan.md"] = tt.statErr
			}

			if isNeeded := w.NewContent().IsBodyNeeded(t.Context(), rev, meta, record, tt.isKnown); isNeeded != tt.isNeeded {
				t.Errorf("IsBodyNeeded = %v, want %v", isNeeded, tt.isNeeded)
			}
		})
	}
}

func TestIsBodyNeeded_SkipsTheBodyOfAListedFile(t *testing.T) {
	w := pulltest.NewWorld(t)
	w.LazyHeavy = true
	w.Build()
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Slides.pdf", []byte("pdf"))
	meta.Kind = note.KindBinary

	if w.NewContent().IsBodyNeeded(t.Context(), rev, meta, transfer.FileRecord{}, false) {
		t.Error("IsBodyNeeded = true, want false for a file listed without its content")
	}
}

func TestApply_DownloadsAFileOfARecordNotKnown(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Plan.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Plan.md", 1)

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, false); err != nil {
		t.Fatal(err)
	}
	if string(w.Files.Created["Plan.md"]) != "plan" {
		t.Errorf("created = %q, want the plan", w.Files.Created["Plan.md"])
	}
}

func TestApply_MovesNoFileOfARecordNotKnown(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "New.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Old.md", 1)
	w.Files.Stats["Old.md"] = domain.FileStat{Path: "Old.md", Size: meta.Size, Hash: meta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, false); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 0 || string(w.Files.Created["New.md"]) != "plan" {
		t.Errorf("moves = %+v, created = %q, want New.md downloaded", w.Transfers.Moves, w.Files.Created["New.md"])
	}
}

func TestApply_KeepsAnEditOfANoteWhoseMetadataChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Plan.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Plan.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Plan.md"] = domain.FileStat{Path: "Plan.md", Size: 6, Hash: note.Hash([]byte("edited"))}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 0 || len(w.Transfers.Moves) != 0 {
		t.Errorf("conflicts = %d, moves = %+v, want the edit kept", len(w.Conflicts.Inputs), w.Transfers.Moves)
	}
	if got, _ := w.Records.Get(record.FileID); got.Version != 2 || got.BaseHash != meta.Hash {
		t.Errorf("record = %+v, want the new head with its content as the base, so the next push sends the edit", got)
	}
}

func TestApply_DoesNotMoveAFileWhoseContentChanged(t *testing.T) {
	w := pulltest.NewWorld(t)
	old, oldMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Old.md", []byte("plan v1"))
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "New.md", []byte("plan v2"))
	record := pulltest.MakeRecord(old, oldMeta, "Old.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Old.md"] = domain.FileStat{Path: "Old.md", Size: 7, Hash: oldMeta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Transfers.Moves) != 0 || string(w.Files.Created["New.md"]) != "plan v2" {
		t.Errorf("moves = %+v, created = %q, want New.md downloaded", w.Transfers.Moves, w.Files.Created["New.md"])
	}
}

func TestApply_AdoptsAMoveWhenBothNamesHaveTheNote(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "New.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Old.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Old.md"] = domain.FileStat{Path: "Old.md", Size: meta.Size, Hash: meta.Hash}
	w.Files.Stats["New.md"] = domain.FileStat{Path: "New.md", Size: meta.Size, Hash: meta.Hash}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 0 || len(w.Transfers.Moves) != 0 {
		t.Errorf("conflicts = %d, moves = %+v, want the move adopted", len(w.Conflicts.Inputs), w.Transfers.Moves)
	}
	if got, _ := w.Records.Get(record.FileID); got.Path != "New.md" {
		t.Errorf("record at %q, want New.md", got.Path)
	}
}

func TestApply_DownloadsAMovedNoteWhoseOldNameIsNotANote(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "New.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Old.md", 1)
	w.SetRecords(record)
	w.Files.StatErr["Old.md"] = host.ErrNotANote

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if string(w.Files.Created["New.md"]) != "plan" {
		t.Errorf("created = %q, want New.md downloaded", w.Files.Created["New.md"])
	}
}

func TestApply_DownloadsNothingForAMoveTheHostRefuses(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 12, pulltest.MakeFileID(1), 2, "New.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Old.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Old.md"] = domain.FileStat{Path: "Old.md", Size: meta.Size, Hash: meta.Hash}
	w.Transfers.MoveErr = host.ErrStale

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Files.Created) != 0 {
		t.Errorf("created = %v, want nothing", w.Files.Created)
	}
}

func TestApply_RefusesAPathThatIsNotANote(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, "Plan.md", []byte("plan"))
	w.Files.StatErr["Plan.md"] = host.ErrNotANote

	err := w.NewContent().Apply(t.Context(), rev, meta, transfer.FileRecord{}, false)

	if writeErr, isWriteErr := transfer.GetWriteError(t.Context(), err); !isWriteErr || writeErr.GetPath() != "Plan.md" {
		t.Errorf("Apply err = %v, want the refusal to write Plan.md", err)
	}
}

func listedSlides(t *testing.T, recordPath string) headFixture {
	t.Helper()
	w := pulltest.NewWorld(t)
	w.LazyHeavy = true
	w.Build()
	old, oldMeta := w.MakeRevision(t, 1, pulltest.MakeFileID(1), 1, recordPath, []byte("pdf v1"))
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "Slides.pdf", []byte("pdf v2"))
	oldMeta.Kind, meta.Kind = note.KindBinary, note.KindBinary
	record := pulltest.MakeRecord(old, oldMeta, recordPath, 1)
	w.SetRecords(record)
	return headFixture{world: w, rev: rev, meta: meta, record: record}
}

func TestApply_EvictsTheContentOfAFileItLists(t *testing.T) {
	f := listedSlides(t, "Slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	w.Files.Stats["Slides.pdf"] = domain.FileStat{Path: "Slides.pdf", Size: 6, Hash: record.BaseHash}
	full := errors.New("the disk is full")
	w.Absent.EvictErr = full

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, full) {
		t.Errorf("Apply err = %v, want %v", err, full)
	}
}

func TestApply_ListsWithoutEvictingAFileNotStored(t *testing.T) {
	tests := []struct {
		name     string
		isListed bool
	}{
		{name: "a file listed already", isListed: true},
		{name: "a file not here", isListed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := listedSlides(t, "Slides.pdf")
			w, rev, meta, record := f.world, f.rev, f.meta, f.record
			if tt.isListed {
				w.Files.StatErr["Slides.pdf"] = host.ErrFileAbsent
				w.Absent.Listed = []host.AbsentFile{{Path: "Slides.pdf", Size: 6, Hash: record.BaseHash}}
			}
			w.Absent.EvictErr = errors.New("the file is open")

			if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
				t.Fatal(err)
			}
			if got, _ := w.Records.Get(record.FileID); got.BaseHash != meta.Hash {
				t.Errorf("record = %+v, want the second head", got)
			}
			if !slices.Equal(w.Progress.GetResult().Applied, []string{"Slides.pdf"}) || len(listRemovals(w)) != 0 {
				t.Errorf("applied = %v, removed = %v, want Slides.pdf applied and nothing removed", w.Progress.GetResult().Applied, listRemovals(w))
			}
		})
	}
}

func TestApply_ReturnsTheErrorOfTheList(t *testing.T) {
	f := listedSlides(t, "Slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	full := errors.New("the disk is full")
	w.Absent.PutErr = full

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, full) {
		t.Errorf("Apply err = %v, want %v", err, full)
	}
}

func TestApply_DropsTheListingOfTheOldNameOfAMovedFile(t *testing.T) {
	f := listedSlides(t, "Old slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	w.Absent.Listed = []host.AbsentFile{{Path: "Old slides.pdf", Size: 6, Hash: record.BaseHash}}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if got := listRemovals(w); !slices.Equal(got, []string{"Old slides.pdf"}) {
		t.Errorf("removed = %v, want [Old slides.pdf]", got)
	}
}

func TestApply_KeepsTheListingOfAnotherFileForARecordNotKnown(t *testing.T) {
	f := listedSlides(t, "Old slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	w.Absent.Listed = []host.AbsentFile{{Path: "Old slides.pdf", Size: 6, Hash: record.BaseHash}}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, false); err != nil {
		t.Fatal(err)
	}
	if got := listRemovals(w); len(got) != 0 {
		t.Errorf("removed = %v, want nothing", got)
	}
}

func TestApply_ReturnsTheErrorOfTheRecordOfAListedFile(t *testing.T) {
	t.Run("the key cannot be sealed", func(t *testing.T) {
		f := listedSlides(t, "Slides.pdf")
		w, rev, meta, record := f.world, f.rev, f.meta, f.record
		locked := errors.New("the keychain is locked")
		w.Crypto.SealErr = locked

		if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, locked) {
			t.Errorf("Apply err = %v, want %v", err, locked)
		}
	})

	t.Run("the old name cannot be read", func(t *testing.T) {
		f := listedSlides(t, "Old slides.pdf")
		w, rev, meta, record := f.world, f.rev, f.meta, f.record
		denied := errors.New("permission denied")
		w.Files.StatErr["Old slides.pdf"] = denied

		if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, denied) {
			t.Errorf("Apply err = %v, want %v", err, denied)
		}
		if applied := w.Progress.GetResult().Applied; len(applied) != 0 {
			t.Errorf("applied = %v, want nothing", applied)
		}
	})
}

func TestApply_ResolvesAMoveOverAnotherFileOnce(t *testing.T) {
	w := pulltest.NewWorld(t)
	rev, meta := w.MakeRevision(t, 2, pulltest.MakeFileID(1), 2, "New.md", []byte("plan"))
	record := pulltest.MakeRecord(rev, meta, "Old.md", 1)
	w.SetRecords(record)
	w.Files.Stats["Old.md"] = domain.FileStat{Path: "Old.md", Size: meta.Size, Hash: meta.Hash}
	w.Files.Stats["New.md"] = domain.FileStat{Path: "New.md", Size: 5, Hash: note.Hash([]byte("notes"))}

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if len(w.Conflicts.Inputs) != 1 || len(w.Transfers.Moves) != 0 {
		t.Errorf("conflicts = %d, moves = %+v, want one conflict and no move", len(w.Conflicts.Inputs), w.Transfers.Moves)
	}
}

func TestApply_ReturnsTheErrorOfDroppingTheOldListing(t *testing.T) {
	f := listedSlides(t, "Old slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	w.Absent.Listed = []host.AbsentFile{{Path: "Old slides.pdf", Size: 6, Hash: record.BaseHash}}
	locked := errors.New("the file is locked")
	w.Transfers.RemoveErr = locked

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); !errors.Is(err, locked) {
		t.Errorf("Apply err = %v, want %v", err, locked)
	}
}

func TestApply_ReportsAConflictWhenTheListedFileChanged(t *testing.T) {
	f := listedSlides(t, "Slides.pdf")
	w, rev, meta, record := f.world, f.rev, f.meta, f.record
	w.Files.Stats["Slides.pdf"] = domain.FileStat{Path: "Slides.pdf", Size: 6, Hash: record.BaseHash}
	w.Absent.EvictErr = host.ErrChanged

	if err := w.NewContent().Apply(t.Context(), rev, meta, record, true); err != nil {
		t.Fatal(err)
	}
	if got := w.Progress.GetResult().Conflicts; !slices.Equal(got, []string{"Slides.pdf"}) {
		t.Errorf("conflicts = %v, want [Slides.pdf]", got)
	}
}
