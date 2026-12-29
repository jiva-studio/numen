package note_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	historydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/history"
	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type vaultList []domain.Vault

func (l vaultList) List() ([]domain.Vault, error) { return l, nil }

func (f undoFixture) restoreChange() *note.RestoreChange {
	return note.NewRestoreChange(f.restoreDeps())
}

func (f undoFixture) restoreDeps() note.RestoreChangeDeps {
	remove := f.remove()
	return note.RestoreChangeDeps{
		Vaults:   vaultList{f.vault},
		Entries:  f.db.Vaults().History(),
		Contents: f.objects,
		Readers:  vaultreader.Readers{},
		Writers:  f.writers,
		Creator:  f.writers,
		Move:     f.moveFile(),
		Remove:   note.NewRemoveFile(&remove),
	}
}

func (f undoFixture) lastEntry(t *testing.T, path string) historydomain.Entry {
	t.Helper()
	entries := f.fileEntries(t, path)
	if len(entries) == 0 {
		t.Fatalf("no entry of %s", path)
	}
	return entries[len(entries)-1]
}

func (f undoFixture) restore(t *testing.T, id historydomain.EntryID) {
	t.Helper()
	if err := f.restoreChange().Execute(t.Context(), f.vault.ID, id); err != nil {
		t.Fatalf("restore of change %d: %v", id, err)
	}
}

func TestRestoreOfAWriteRestoresTheContentBefore(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(t.Context(), t, "Heat.md", heatAfter)

	f.restore(t, f.lastEntry(t, "Heat.md").ID)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the restore", got)
	}
}

func TestARestoreRightAfterASaveKeepsTheSaveInTheHistory(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(t.Context(), t, "Heat.md", heatAfter)
	save := f.lastEntry(t, "Heat.md")
	f.clock.Advance(2 * time.Second)

	f.restore(t, save.ID)

	entries := f.fileEntries(t, "Heat.md")
	if len(entries) != 2 {
		t.Fatalf("a save and its restore 2 s later made %d entries: %+v", len(entries), entries)
	}
	if entries[0].HashAfter != domain.HashContent([]byte(heatAfter)) {
		t.Errorf("the save goes to %s, want the content it wrote", entries[0].HashAfter)
	}
}

func TestRestoreOfAPluginWriteRestoresTheContentBefore(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(vaultdomain.WithCaller(t.Context(), "md.numen.importers.clip"), t, "Cold.md", coldAfter)

	f.restore(t, f.lastEntry(t, "Cold.md").ID)

	if got := f.read(t, "Cold.md"); got != coldBefore {
		t.Errorf("Cold.md reads %q after the restore", got)
	}
}

func TestRestoreOfACreationSendsTheNoteToTheTrash(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.create(t.Context(), t, "Warm.md", warm)

	f.restore(t, f.lastEntry(t, "Warm.md").ID)

	if f.exists("Warm.md") {
		t.Error("the created note is still in the vault")
	}
	if _, ok := f.findInTrash(t, warm); !ok {
		t.Error("the created note is not in the vault's trash")
	}
}

func TestRestoreOfAMoveMovesTheNoteBack(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	if _, _, err := f.moveFile().Execute(t.Context(), f.vault, "Heat.md", "Physics/Heat.md"); err != nil {
		t.Fatal(err)
	}

	f.restore(t, f.lastEntry(t, "Physics/Heat.md").ID)

	if got := f.read(t, "Heat.md"); got != heatBefore {
		t.Errorf("Heat.md reads %q after the restore", got)
	}
	if f.exists("Physics/Heat.md") {
		t.Error("the moved note is still where the move put it")
	}
}

func TestRestoreOfARemovalMovesTheNoteBackFromTheTrash(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Steam.md": steam})
	if _, err := f.remove().Execute(t.Context(), f.vault, "Steam.md"); err != nil {
		t.Fatal(err)
	}
	trashed, ok := f.findInTrash(t, steam)
	if !ok {
		t.Fatal("the removal did not put the note in the trash")
	}

	f.restore(t, f.lastEntry(t, trashed).ID)

	if got := f.read(t, "Steam.md"); got != steam {
		t.Errorf("Steam.md reads %q after the restore", got)
	}
	if path, ok := f.findInTrash(t, steam); ok {
		t.Errorf("the removed note is still in the trash at %s", path)
	}
}

func TestRestoreOfADeletionRestoresTheContent(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Steam.md": steam})
	f.write(t.Context(), t, "Steam.md", steam+"It condenses on glass.\n")
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Steam.md", steam)
	f.clock.Advance(time.Minute)
	deleter, err := f.writers.Open(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := deleter.Remove(t.Context(), "Steam.md"); err != nil {
		t.Fatal(err)
	}

	f.restore(t, f.lastEntry(t, "Steam.md").ID)

	if got := f.read(t, "Steam.md"); got != steam {
		t.Errorf("Steam.md reads %q after the restore", got)
	}
}

func TestRestoreOfTheLatestChangeAppliesOverAChangeMadeOutsideTheCore(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(t.Context(), t, "Cold.md", coldAfter)
	f.writeOutside(t, "Cold.md", coldMine)

	f.restore(t, f.lastEntry(t, "Cold.md").ID)

	if got := f.read(t, "Cold.md"); got != coldBefore {
		t.Errorf("Cold.md reads %q, want the content before the latest change", got)
	}
}

func TestRestoreRefusesAChangeWithALaterChangeOfTheFile(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Cold.md", coldAfter)
	agentWrite := f.lastEntry(t, "Cold.md")
	f.clock.Advance(time.Minute)
	f.write(t.Context(), t, "Cold.md", coldMine)

	err := f.restoreChange().Execute(t.Context(), f.vault.ID, agentWrite.ID)

	if !errors.Is(err, historydomain.ErrChangedSince) {
		t.Errorf("the restore answered %v, want ErrChangedSince", err)
	}
	if got := f.read(t, "Cold.md"); got != coldMine {
		t.Errorf("Cold.md reads %q, want the later change kept", got)
	}
}

func TestRestoreRefusesAWriteOfANoteMovedAfterIt(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
	f.write(t.Context(), t, "Cold.md", coldAfter)
	write := f.lastEntry(t, "Cold.md")
	f.clock.Advance(time.Minute)
	if _, _, err := f.moveFile().Execute(t.Context(), f.vault, "Cold.md", "Physics/Cold.md"); err != nil {
		t.Fatal(err)
	}

	err := f.restoreChange().Execute(t.Context(), f.vault.ID, write.ID)

	if !errors.Is(err, historydomain.ErrChangedSince) {
		t.Errorf("the restore answered %v, want ErrChangedSince", err)
	}
	if got := f.read(t, "Physics/Cold.md"); got != coldAfter {
		t.Errorf("Physics/Cold.md reads %q, want the moved note kept", got)
	}
}

func TestRestoreRefusesAWriteWithoutContentBefore(t *testing.T) {
	t.Parallel()
	large := "# Atlas\n" + strings.Repeat("Mountains and rivers.\n", 1<<20/20)
	f := openUndoFixture(t, map[string]string{"Atlas.md": large})
	f.write(t.Context(), t, "Atlas.md", large+"The last page.\n")

	err := f.restoreChange().Execute(t.Context(), f.vault.ID, f.lastEntry(t, "Atlas.md").ID)

	if !errors.Is(err, historydomain.ErrContentNotKept) {
		t.Errorf("the restore answered %v, want ErrContentNotKept", err)
	}
	if got := f.read(t, "Atlas.md"); got != large+"The last page.\n" {
		t.Error("the refused restore changed the note")
	}
}

func TestRestoreRefusesAnUnknownChangeAndAVaultNotOnTheList(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(t.Context(), t, "Heat.md", heatAfter)
	id := f.lastEntry(t, "Heat.md").ID

	if err := f.restoreChange().Execute(t.Context(), f.vault.ID, id+1); !errors.Is(err, historydomain.ErrEntryNotFound) {
		t.Errorf("an unknown change answered %v, want ErrEntryNotFound", err)
	}
	if err := f.restoreChange().Execute(t.Context(), "01JVAULTCHEMISTRY000000000", id); !errors.Is(err, vaultdomain.ErrUnknown) {
		t.Errorf("a vault not on the list answered %v, want ErrUnknown", err)
	}
}

func TestTheWriteOfARestoreIsRecordedAsThePersons(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Heat.md": heatBefore})
	f.write(asAgent(t.Context(), heatRun), t, "Heat.md", heatAfter)
	f.clock.Advance(time.Minute)

	f.restore(t, f.lastEntry(t, "Heat.md").ID)

	last := f.lastEntry(t, "Heat.md")
	if last.Caller != "" || last.ChangeSet != "" || last.HashAfter != domain.HashContent([]byte(heatBefore)) {
		t.Errorf("the write of the restore was recorded as %+v", last)
	}
}

// savingAfterCheck is the history in which a save lands right after the check for later changes of a file.
type savingAfterCheck struct {
	note.ChangeEntries
	save func()
}

func (s savingAfterCheck) HasChangeAfter(
	ctx context.Context, vaultID domain.VaultID, path string, after historydomain.Position,
) (bool, error) {
	isChanged, err := s.ChangeEntries.HasChangeAfter(ctx, vaultID, path, after)
	s.save()
	return isChanged, err
}

func (f undoFixture) restoreWithSave(t *testing.T, id historydomain.EntryID, save func()) error {
	t.Helper()
	deps := f.restoreDeps()
	deps.Entries = savingAfterCheck{ChangeEntries: deps.Entries, save: save}
	return note.NewRestoreChange(deps).Execute(t.Context(), f.vault.ID, id)
}

func TestRestoreKeepsASaveMadeDuringIt(t *testing.T) {
	t.Parallel()
	for _, example := range []struct {
		name   string
		path   string
		change func(t *testing.T, f undoFixture)
	}{
		{name: "of a write", path: "Cold.md", change: func(t *testing.T, f undoFixture) {
			t.Helper()
			f.write(t.Context(), t, "Cold.md", coldAfter)
		}},
		{name: "of a creation", path: "Warm.md", change: func(t *testing.T, f undoFixture) {
			t.Helper()
			f.create(t.Context(), t, "Warm.md", warm)
		}},
		{name: "of a move", path: "Physics/Cold.md", change: func(t *testing.T, f undoFixture) {
			t.Helper()
			if _, _, err := f.moveFile().Execute(t.Context(), f.vault, "Cold.md", "Physics/Cold.md"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(example.name, func(t *testing.T) {
			t.Parallel()
			f := openUndoFixture(t, map[string]string{"Cold.md": coldBefore})
			example.change(t, f)
			id := f.lastEntry(t, example.path).ID
			f.clock.Advance(time.Minute)

			err := f.restoreWithSave(t, id, func() { f.write(t.Context(), t, example.path, coldMine) })

			if !errors.Is(err, historydomain.ErrChangedSince) {
				t.Errorf("the restore answered %v, want ErrChangedSince", err)
			}
			if got := f.read(t, example.path); got != coldMine {
				t.Errorf("%s reads %q, want the save kept", example.path, got)
			}
		})
	}
}

func TestRestoreOfADeletionKeepsAFileCreatedDuringIt(t *testing.T) {
	t.Parallel()
	f := openUndoFixture(t, map[string]string{"Steam.md": steam})
	f.write(t.Context(), t, "Steam.md", steam+"It condenses on glass.\n")
	f.clock.Advance(time.Minute)
	deleter, err := f.writers.Open(f.vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := deleter.Remove(t.Context(), "Steam.md"); err != nil {
		t.Fatal(err)
	}
	id := f.lastEntry(t, "Steam.md").ID
	f.clock.Advance(time.Minute)

	err = f.restoreWithSave(t, id, func() { f.writeOutside(t, "Steam.md", coldMine) })

	if !errors.Is(err, historydomain.ErrChangedSince) {
		t.Errorf("the restore answered %v, want ErrChangedSince", err)
	}
	if got := f.read(t, "Steam.md"); got != coldMine {
		t.Errorf("Steam.md reads %q, want the new file kept", got)
	}
}
