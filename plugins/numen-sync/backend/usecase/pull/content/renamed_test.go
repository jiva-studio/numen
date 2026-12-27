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
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

// renamedFile is a world whose person moved a synced file from one path to another, and a head with a new text of it.
type renamedFile struct {
	world  *pulltest.World
	head   *note.StoredRevision
	meta   note.Meta
	record transfer.FileRecord
}

func makeRenamedFile(t *testing.T, from, to, headPath string) renamedFile {
	t.Helper()
	w := pulltest.NewWorld(t)
	base, baseMeta := w.MakeRevision(t, 5, pulltest.MakeFileID(1), 1, from, []byte("milk"))
	head, meta := w.MakeRevision(t, 6, pulltest.MakeFileID(1), 2, headPath, []byte("eggs"))
	record := pulltest.MakeRecord(base, baseMeta, from, 1)
	w.SetRecords(record)
	w.Files.Stats[to] = domain.FileStat{Path: to, Size: baseMeta.Size, Hash: baseMeta.Hash}
	w.Moves.Paths = map[string]string{from: to}
	return renamedFile{world: w, head: head, meta: meta, record: record}
}

func (r renamedFile) apply(t *testing.T) {
	t.Helper()
	if err := r.world.NewContent().Apply(t.Context(), r.head, r.meta, r.record, true); err != nil {
		t.Fatalf("Apply() err = %v", err)
	}
}

func (r renamedFile) wantRecord(t *testing.T, path string) {
	t.Helper()
	got, isKnown := r.world.Records.Get(r.record.FileID)
	if !isKnown || got.Path != path || got.BaseHash != r.meta.Hash || !bytes.Equal(got.HeadRev, r.head.ID) {
		t.Errorf("record = %+v (known=%v), want %s at the new head", got, isKnown, path)
	}
}

func TestApply_WritesAChangeIntoTheFileThePersonMoved(t *testing.T) {
	for name, paths := range map[string][2]string{
		"another name":        {"Shopping list.md", "Groceries.md"},
		"another letter case": {"Shopping list.md", "shopping list.md"},
		"another folder":      {"Food/Shopping list.md", "Meals/Shopping list.md"},
	} {
		t.Run(name, func(t *testing.T) {
			from, to := paths[0], paths[1]
			renamed := makeRenamedFile(t, from, to, from)
			w := renamed.world

			renamed.apply(t)

			if string(w.Files.Written[to]) != "eggs" || len(w.Files.Written) != 1 || len(w.Files.Created) != 0 {
				t.Errorf("written = %q, created = %q, want the new text in %s only", w.Files.Written, w.Files.Created, to)
			}
			if got := w.Progress.GetResult().Applied; !slices.Equal(got, []string{to}) {
				t.Errorf("applied = %v, want [%s]", got, to)
			}
			renamed.wantRecord(t, from)
		})
	}
}

func TestApply_PlacesAChangedFileOfAnotherKindWhereThePersonMovedIt(t *testing.T) {
	renamed := makeRenamedFile(t, "Papers/Report.pdf", "Papers/Summary.pdf", "Papers/Report.pdf")
	renamed.meta.Kind = note.KindBinary

	renamed.apply(t)

	if got := renamed.world.Transfers.Placed; !slices.Equal(got, []string{"Papers/Summary.pdf"}) {
		t.Errorf("placed = %v, want the file at its new path only", got)
	}
	renamed.wantRecord(t, "Papers/Report.pdf")
}

func TestApply_ListsAChangedFileWithoutItsContentWhereThePersonMovedIt(t *testing.T) {
	renamed := makeRenamedFile(t, "Report.pdf", "Summary.pdf", "Report.pdf")
	w := renamed.world
	w.Files.StatErr["Summary.pdf"] = host.ErrFileAbsent
	w.Absent.Listed = []host.AbsentFile{{Path: "Summary.pdf", Hash: renamed.record.BaseHash, Size: renamed.record.Size}}

	renamed.apply(t)

	if len(w.Absent.Put) != 1 || w.Absent.Put[0].Path != "Summary.pdf" || w.Absent.Put[0].Hash != renamed.meta.Hash {
		t.Errorf("listed = %+v, want the new content at Summary.pdf", w.Absent.Put)
	}
	renamed.wantRecord(t, "Report.pdf")
}

func TestApply_KeepsTheTextOfAMovedFileChangedOnBothSidesInACopy(t *testing.T) {
	renamed := makeRenamedFile(t, "Shopping list.md", "Groceries.md", "Shopping list.md")
	w := renamed.world
	edited := domain.FileStat{Path: "Groceries.md", Size: 5, Hash: note.Hash([]byte("bread"))}
	w.Files.Stats["Groceries.md"] = edited
	w.Conflicts.Outcome = ports.ConflictOutcome{Applied: []string{"Groceries.md"}, Copy: "Groceries (conflict).md"}

	renamed.apply(t)

	if len(w.Conflicts.Inputs) != 1 || w.Conflicts.Inputs[0].Path != "Groceries.md" || w.Conflicts.Inputs[0].Local.Stat != edited {
		t.Fatalf("conflicts = %+v, want one at Groceries.md over the edited text", w.Conflicts.Inputs)
	}
	if got := w.Progress.GetResult().Resolved; !slices.Equal(got, []string{"Groceries.md"}) {
		t.Errorf("resolved = %v, want [Groceries.md]", got)
	}
	renamed.wantRecord(t, "Shopping list.md")
}

func TestApply_SettlesAMovedFileThatChangesDuringTheWrite(t *testing.T) {
	renamed := makeRenamedFile(t, "Shopping list.md", "Groceries.md", "Shopping list.md")
	w := renamed.world
	w.Files.WriteErr = host.ErrStale

	renamed.apply(t)

	if len(w.Conflicts.Inputs) != 1 || w.Conflicts.Inputs[0].Path != "Groceries.md" {
		t.Errorf("conflicts = %+v, want one at Groceries.md", w.Conflicts.Inputs)
	}
}

func TestApply_UsesTheNameOfTheServerForAFileMovedOnBothComputers(t *testing.T) {
	renamed := makeRenamedFile(t, "Shopping list.md", "Groceries.md", "Food.md")
	w := renamed.world

	renamed.apply(t)

	if string(w.Files.Created["Food.md"]) != "eggs" {
		t.Errorf("created = %q, want the new text at Food.md", w.Files.Created)
	}
	if removed := w.Transfers.Removals; len(removed) != 1 || removed[0].Path != "Groceries.md" {
		t.Errorf("removed = %+v, want the old text at Groceries.md", removed)
	}
	renamed.wantRecord(t, "Food.md")
}

func TestApply_MovesAFileMovedOnBothComputersToTheNameOfTheServer(t *testing.T) {
	moved := makeMovedFile(t, 4, "Food.md")
	w := moved.world
	w.Files.Stats["Groceries.md"] = domain.FileStat{Path: "Groceries.md", Size: moved.meta.Size, Hash: moved.meta.Hash}
	w.Moves.Paths = map[string]string{"old.md": "Groceries.md"}

	if err := w.NewContent().Apply(t.Context(), moved.rev, moved.meta, moved.record, true); err != nil {
		t.Fatal(err)
	}

	if moves := w.Transfers.Moves; len(moves) != 1 || moves[0].From != "Groceries.md" || moves[0].To != "Food.md" {
		t.Errorf("moves = %+v, want Groceries.md to Food.md", moves)
	}
	if len(w.Files.Created) != 0 {
		t.Errorf("created = %q, want no second file", w.Files.Created)
	}
}

func TestApply_ReturnsTheErrorOfLookingForMovedFiles(t *testing.T) {
	renamed := makeRenamedFile(t, "Shopping list.md", "Groceries.md", "Shopping list.md")
	wantErr := errors.New("read the feed")
	renamed.world.Moves.Err = wantErr

	err := renamed.world.NewContent().Apply(t.Context(), renamed.head, renamed.meta, renamed.record, true)

	if !errors.Is(err, wantErr) || len(renamed.world.Files.Created) != 0 {
		t.Errorf("Apply() = %v with created %q, want %v and no file", err, renamed.world.Files.Created, wantErr)
	}
}
