package apply_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/pulltest"
)

func TestApplyPage_SkipsTheNotesWhosePathIsAFolderOrRunsThroughAFileAndAppliesTheRest(t *testing.T) {
	w := pulltest.NewWorld(t)
	plain, _ := w.MakeRevision(t, 5, pulltest.MakeFileID(1), 1, "Plain.md", []byte("plain"))
	taken, _ := w.MakeRevision(t, 6, pulltest.MakeFileID(2), 1, "Taken.md", []byte("taken"))
	inner, _ := w.MakeRevision(t, 7, pulltest.MakeFileID(3), 1, "Notes/Inner.md", []byte("inner"))
	after, _ := w.MakeRevision(t, 8, pulltest.MakeFileID(4), 1, "After.md", []byte("after"))
	// The core answers ErrIsFolder both for a folder at the path and for a path that runs through a file.
	w.Files.StatErr["Taken.md"], w.Files.StatErr["Notes/Inner.md"] = host.ErrIsFolder, host.ErrIsFolder

	if err := applyPage(t, w, plain, taken, inner, after); err != nil {
		t.Fatalf("ApplyPage() = %v, want nil", err)
	}

	if created := slices.Sorted(maps.Keys(w.Files.Created)); !slices.Equal(created, []string{"After.md", "Plain.md"}) {
		t.Errorf("created = %v, want After.md and Plain.md", created)
	}
	if len(w.Files.Written) != 0 || len(w.Transfers.Moves) != 0 || len(w.Transfers.Removals) != 0 {
		t.Errorf("written = %v, moves = %+v, removals = %+v, want none", w.Files.Written, w.Transfers.Moves, w.Transfers.Removals)
	}
	if got := w.ReadUnsaved(t); !slices.Equal(got, []string{"Taken.md", "Notes/Inner.md"}) {
		t.Errorf("unsaved = %v, want [Taken.md Notes/Inner.md]", got)
	}
	if at, isHeld := pulltest.GetHold(w.Progress); !isHeld || at != 5 {
		t.Errorf("hold = (%d, %v), want (5, true): the position moves past the note applied before", at, isHeld)
	}
}
