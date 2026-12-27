package note_test

import (
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/index"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	heatBefore = "# Heat\nHeat flows from the warmer body.\n"
	heatAfter  = "# Heat\nHeat flows from the warmer body to the colder one.\n"
	heatLater  = "# Heat\nHeat flows from the warmer body to the colder one, never back.\n"
	coldBefore = "# Cold\nCold is the absence of heat.\n"
	coldAfter  = "# Cold\nCold is less heat, not a substance.\n"
	coldMine   = "# Cold\nMy own words about cold.\n"
	steam      = "# Steam\nWater above its boiling point.\n"
	warm       = "# Warm\nBetween heat and cold.\n"
)

func TestUndoOfARunRestoresTheNotesItWrote(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Steam.md": steam})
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
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": "# Cold\nSee [[Heat]].\n"})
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

func TestTheWritesOfAnUndoAreThePersonsInAChangeSetThatRevertsTheRun(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.clock.Advance(time.Minute)

	f.undo(t, heatRun)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 2 {
		t.Fatalf("%d entries after a write and its undo: %+v", len(entries), entries)
	}
	last := entries[1]
	if last.Caller != "" || last.ChangeSet == "" || last.ChangeSet == heatRun || last.RevertsChangeSet != heatRun || last.HashAfter != domain.HashContent([]byte(heatBefore)) {
		t.Errorf("the write of the undo was recorded as %+v", last)
	}
	if run := f.changeSetEntries(t, heatRun); len(run) != 1 {
		t.Errorf("the undo added to the run: %+v", run)
	}
}

func TestUndoOfARunSkipsTheWritesOfAnotherRun(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.write(asAgent(t.Context(), otherRun), t, "Cold.md", coldAfter)

	f.undo(t, heatRun)

	if got := f.read(t, "Cold.md"); got != coldAfter {
		t.Errorf("Cold.md reads %q, want the write of the other run left", got)
	}
}

func (f undoFixture) isReverted(t *testing.T, changeSet string) bool {
	t.Helper()
	entries := f.changeSetEntries(t, changeSet)
	if len(entries) == 0 {
		t.Fatalf("change set %s has no entry", changeSet)
	}
	return entries[len(entries)-1].IsReverted
}

func (f undoFixture) findRevert(t *testing.T, path, changeSet string) string {
	t.Helper()
	for _, entry := range f.fileEntries(t, path) {
		if entry.RevertsChangeSet == changeSet {
			return entry.ChangeSet
		}
	}
	t.Fatalf("no entry of %s reverts %s", path, changeSet)
	return ""
}

func TestAnUndoIsUndoneByUndoingItsChangeSet(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.undo(t, heatRun)
	undo := f.findRevert(t, "Heat.md", heatRun)

	res := f.undo(t, undo)

	if got := f.read(t, "Heat.md"); got != heatAfter {
		t.Errorf("Heat.md reads %q after the undo of the undo", got)
	}
	if !slices.Equal(res.Undone, []string{"Heat.md"}) {
		t.Errorf("the undo answered %+v", res)
	}
	if !f.isReverted(t, undo) {
		t.Error("the undone undo is not reverted")
	}
	if redo := f.findRevert(t, "Heat.md", undo); f.isReverted(t, redo) {
		t.Error("the undo of the undo is reverted")
	}
	if f.isReverted(t, heatRun) {
		t.Error("the run is reverted while its changes are back")
	}

	f.undo(t, heatRun)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the second undo of the run", got)
	}
	if !f.isReverted(t, heatRun) {
		t.Error("the run is not reverted after its second undo")
	}
}

func TestAnUndoOfACreationAndARemovalIsUndone(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Steam.md": steam})
	ctx := asAgent(t.Context(), heatRun)
	f.create(ctx, t, "Warm.md", warm)
	if _, err := f.remove().Execute(ctx, f.vault, "Steam.md"); err != nil {
		t.Fatal(err)
	}
	f.undo(t, heatRun)
	undo := f.changeSetEntries(t, heatRun)[0]
	entries := f.fileEntries(t, "Steam.md")

	res := f.undo(t, entries[len(entries)-1].ChangeSet)

	if f.exists("Steam.md") {
		t.Errorf("the removed note is back after the undo of the undo of %+v: %+v", undo, res)
	}
	if got := f.read(t, "Warm.md"); got != warm {
		t.Errorf("Warm.md reads %q after the undo of the undo: %+v", got, res)
	}
}

func TestAPartialUndoRevertsTheChangeSet(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore, "Cold.md": coldBefore})
	ctx := asAgent(t.Context(), heatRun)
	f.write(ctx, t, "Heat.md", heatAfter)
	f.write(ctx, t, "Cold.md", coldAfter)
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Cold.md", coldMine)

	f.undo(t, heatRun)

	if !f.isReverted(t, heatRun) {
		t.Error("the run is not reverted after an undo that kept one note")
	}
}

func TestAnUndoThatWritesNothingRecordsNothing(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Cold.md", coldAfter)
	f.writeOutside(t, "Cold.md", coldMine)

	f.undo(t, heatRun)

	if f.isReverted(t, heatRun) {
		t.Error("the run is reverted by an undo that wrote nothing")
	}
	if entries := f.fileEntries(t, "Cold.md"); len(entries) != 1 {
		t.Errorf("the undo recorded %+v", entries)
	}
}

func TestAWriteOfARunAfterItsUndoIsNotReverted(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	ctx := asAgent(t.Context(), heatRun)
	f.write(ctx, t, "Heat.md", heatAfter)
	f.undo(t, heatRun)

	f.write(ctx, t, "Heat.md", heatLater)

	if f.isReverted(t, heatRun) {
		t.Error("the write made after the undo is reverted")
	}
}

func TestARevertedChangeSetStaysRevertedAfterARestart(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.undo(t, heatRun)
	if err := f.db.Close(); err != nil {
		t.Fatal(err)
	}

	db, err := index.Open(t.Context(), f.indexPath, index.DisableSync())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, db)
	f.db = db

	if !f.isReverted(t, heatRun) {
		t.Error("the run is not reverted after a restart")
	}
}
