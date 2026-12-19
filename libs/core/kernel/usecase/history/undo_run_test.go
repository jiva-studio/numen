package history_test

import (
	"context"
	"slices"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	coldBefore = "# Cold\nCold is the absence of heat.\n"
	coldAfter  = "# Cold\nCold is less heat, not a substance.\n"
	coldMine   = "# Cold\nMy own words about cold.\n"
	steam      = "# Steam\nWater above its boiling point.\n"
	warm       = "# Warm\nBetween heat and cold.\n"
)

// moveThroughNotes moves a file back through the move use case, so the links to it are repaired.
type moveThroughNotes struct{ move note.MoveFile }

func (m moveThroughNotes) MoveFile(ctx context.Context, v domain.Vault, from, to string) error {
	_, _, err := m.move.Execute(ctx, v, from, to)
	return err
}

// trashThroughNotes sends a file to the vault's trash through the remove use case.
type trashThroughNotes struct{ remove note.RemoveFile }

func (r trashThroughNotes) TrashFile(ctx context.Context, v domain.Vault, path string) error {
	_, _, err := r.remove.Execute(ctx, v, path)
	return err
}

func (f historyFixture) undoRun() *history.UndoRun {
	remove := f.remove()
	return history.NewUndoRun(history.UndoRunDeps{
		Entries:  f.db.Vaults().History(),
		Contents: f.objects,
		Readers:  vaultreader.Readers{},
		Writers:  f.writers,
		Mover:    moveThroughNotes{move: f.moveFile()},
		Trash:    trashThroughNotes{remove: note.NewRemoveFile(&remove)},
	})
}

func (f historyFixture) undo(t *testing.T, run string) historydomain.UndoResult {
	t.Helper()
	res, err := f.undoRun().Execute(t.Context(), f.vault, run)
	if err != nil {
		t.Fatalf("undo of %s: %v", run, err)
	}
	return res
}

func TestUndoOfARunRestoresTheNotesItWrote(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
	ctx := asAgent(t.Context(), heatRun)
	f.write(ctx, t, "Heat.md", heatAfter)
	f.write(ctx, t, "Cold.md", coldAfter)

	res := f.undo(t, heatRun)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the undo", got)
	}
	if got := f.read(t, "Cold.md"); got != coldBefore {
		t.Errorf("Cold.md reads %q after the undo", got)
	}
	slices.Sort(res.Undone)
	if !slices.Equal(res.Undone, []string{"Cold.md", "Heat.md"}) || len(res.Kept) != 0 {
		t.Errorf("the undo answered %+v", res)
	}
}

func TestUndoOfARunRestoresTheContentBeforeTheFirstOfSeveralWrites(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	ctx := asAgent(t.Context(), heatRun)
	f.write(ctx, t, "Heat.md", heatAfter)
	f.clock.Advance(time.Second)
	f.write(ctx, t, "Heat.md", heatLater)

	f.undo(t, heatRun)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the undo, want its content before the run", got)
	}
}

func TestUndoOfARunKeepsANoteThePersonChangedSinceAndNamesIt(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
	ctx := asAgent(t.Context(), heatRun)
	f.write(ctx, t, "Heat.md", heatAfter)
	f.write(ctx, t, "Cold.md", coldAfter)
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Cold.md", coldMine)

	res := f.undo(t, heatRun)

	if got := f.read(t, "Cold.md"); got != coldMine {
		t.Errorf("Cold.md reads %q, want the change of the person kept", got)
	}
	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the undo", got)
	}
	if !slices.Equal(res.Kept, []string{"Cold.md"}) || !slices.Equal(res.Undone, []string{"Heat.md"}) {
		t.Errorf("the undo answered %+v, want Heat.md undone and Cold.md kept", res)
	}
}

func TestUndoOfARunKeepsANoteAnotherProgramChangedSince(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Cold.md", coldAfter)
	f.writeOutside(t, "Cold.md", coldMine)

	res := f.undo(t, heatRun)

	if got := f.read(t, "Cold.md"); got != coldMine {
		t.Errorf("Cold.md reads %q, want the change of the other program kept", got)
	}
	if !slices.Equal(res.Kept, []string{"Cold.md"}) || len(res.Undone) != 0 {
		t.Errorf("the undo answered %+v, want Cold.md kept", res)
	}
}

func TestUndoOfARunSendsANoteItCreatedToTheTrash(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.create(asAgent(t.Context(), heatRun), t, "Warm.md", warm)

	res := f.undo(t, heatRun)

	if f.exists("Warm.md") {
		t.Error("the note the run created is still in the vault")
	}
	if _, ok := f.findInTrash(t, warm); !ok {
		t.Error("the note the run created is not in the vault's trash")
	}
	if !slices.Equal(res.Undone, []string{"Warm.md"}) {
		t.Errorf("the undo answered %+v", res)
	}
}

func TestUndoOfARunKeepsANoteItCreatedThatChangedSince(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.create(asAgent(t.Context(), heatRun), t, "Warm.md", warm)
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Warm.md", warm+"My own line.\n")

	res := f.undo(t, heatRun)

	if got := f.read(t, "Warm.md"); got != warm+"My own line.\n" {
		t.Errorf("Warm.md reads %q, want the change of the person kept", got)
	}
	if !slices.Equal(res.Kept, []string{"Warm.md"}) {
		t.Errorf("the undo answered %+v, want Warm.md kept", res)
	}
}

func TestUndoOfARunMovesANoteItRemovedBack(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Steam.md": steam})
	if _, err := f.remove().Execute(asAgent(t.Context(), heatRun), f.vault, "Steam.md"); err != nil {
		t.Fatal(err)
	}
	if f.exists("Steam.md") {
		t.Fatal("the removal left the note in place")
	}

	f.undo(t, heatRun)

	if got := f.read(t, "Steam.md"); got != steam {
		t.Errorf("Steam.md reads %q after the undo", got)
	}
	if path, ok := f.findInTrash(t, steam); ok {
		t.Errorf("the removed note is still in the trash at %s", path)
	}
}

func TestUndoOfARunMovesANoteItMovedBack(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": "# Cold\nSee [[Heat]].\n"})
	if _, _, err := f.moveFile().Execute(asAgent(t.Context(), heatRun), f.vault, "Heat.md", "Physics/Heat.md"); err != nil {
		t.Fatal(err)
	}

	f.undo(t, heatRun)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the undo", got)
	}
	if f.exists("Physics/Heat.md") {
		t.Error("the moved note is still where the run put it")
	}
}

func TestTheWritesOfAnUndoAreRecordedAsThePersons(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.clock.Advance(time.Minute)

	f.undo(t, heatRun)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 2 {
		t.Fatalf("%d entries after a write and its undo: %+v", len(entries), entries)
	}
	last := entries[1]
	if last.Caller != "" || last.Run != "" || last.HashAfter != domain.HashContent([]byte(heatBefore)) {
		t.Errorf("the write of the undo was recorded as %+v", last)
	}
	if run := f.runEntries(t, heatRun); len(run) != 1 {
		t.Errorf("the undo added to the run: %+v", run)
	}
}

func TestUndoOfARunLeavesTheWritesOfAnotherRun(t *testing.T) {
	f := openHistoryFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.write(asAgent(t.Context(), otherRun), t, "Cold.md", coldAfter)

	f.undo(t, heatRun)

	if got := f.read(t, "Cold.md"); got != coldAfter {
		t.Errorf("Cold.md reads %q, want the write of the other run left", got)
	}
}
