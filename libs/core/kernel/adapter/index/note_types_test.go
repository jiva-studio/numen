package index

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func saveTypedNote(t *testing.T, db *DB, vault domain.Vault, path, title string, kind domain.NoteType) {
	t.Helper()

	n := domain.Note{
		FileStat: domain.FileStat{Path: path, Kind: domain.KindNote, Size: 100, ModTime: getWalkedTime()},
		Title:    title,
		Type:     kind,
		Body:     title,
	}
	if err := saveCut(t.Context(), db, vault.ID, []domain.Note{n}); err != nil {
		t.Fatal(err)
	}
}

// A note carrying no type is a note.
func TestANoteWhoseFileReturnsNothingIsANote(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveNamedNote(t, db, getFirstVault(), "notes/entropy.md", "Entropy")

	target, err := db.Notes().Queries().GetTypes(t.Context(), getFirstVault().ID, []string{"notes/entropy.md"})
	if err != nil {
		t.Fatal(err)
	}
	if target["notes/entropy.md"] != domain.TypeNote {
		t.Errorf("the index calls it %q, want %q", target["notes/entropy.md"], domain.TypeNote)
	}
}

// The notes of one type in one vault leave out the notes of that type in another vault.
//
// The two vaults share no word, and both directions are asserted: a leak in either is a note whose
// path cannot be mistaken for one of this vault's.
func TestTheNotesOfATypeInOneVaultAreNotAnotherVaultsNotes(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveTypedNote(t, db, getFirstVault(), "sheets/animal.md", "Animal", formType)
	saveTypedNote(t, db, getFirstVault(), "samples/mammals.md", "Mammals", sampleType)
	saveTypedNote(t, db, getSecond(), "patterns/quasar.md", "Quasar", formType)
	saveTypedNote(t, db, getSecond(), "collections/pulsars.md", "Pulsars", sampleType)

	for _, target := range []struct {
		vault domain.Vault
		want  string
	}{
		{getFirstVault(), "sheets/animal.md"},
		{getSecond(), "patterns/quasar.md"},
	} {
		found, err := db.Notes().Queries().ListPathsOfType(t.Context(), target.vault.ID, formType)
		if err != nil {
			t.Fatal(err)
		}
		if len(found) != 1 || found[0] != target.want {
			t.Errorf("%s answered with %v, and it holds %s", target.vault.Name, found, target.want)
		}
	}
}

// The type of every entry of a folder is one query, so a file tree distinguishes a
// typed note from a plain note without opening either.
func TestTheTypeOfEveryEntryOfAFolderIsOneQuestion(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveTypedNote(t, db, getFirstVault(), "mixed/mammals.md", "Mammals", sampleType)
	saveTypedNote(t, db, getFirstVault(), "mixed/animal.md", "Animal", formType)
	saveTypedNote(t, db, getFirstVault(), "mixed/reading.md", "Reading", domain.TypeNote)
	saveTypedNote(t, db, getSecond(), "mixed/quasars.md", "Quasars", sampleType)

	target, err := db.Notes().Queries().GetTypes(t.Context(), getFirstVault().ID, []string{
		"mixed/mammals.md", "mixed/animal.md", "mixed/reading.md",
		"mixed/quasars.md", "mixed/llama.jpg",
	})
	if err != nil {
		t.Fatal(err)
	}

	for path, want := range map[string]domain.NoteType{
		"mixed/mammals.md": sampleType,
		"mixed/animal.md":  formType,
		"mixed/reading.md": domain.TypeNote,
	} {
		if target[path] != want {
			t.Errorf("%s is %q, want %q", path, target[path], want)
		}
	}
	// A path of another vault and a path the index holds nothing at are both
	// absent, and a listing draws such an entry as the file it is.
	if _, hasType := target["mixed/quasars.md"]; hasType {
		t.Error("folder received note type from different vault at same path")
	}
	if _, renderedVal := target["mixed/llama.jpg"]; renderedVal {
		t.Error("a file the index holds no note at was given a type")
	}
}

// A note saved again with another type carries that type, and the column holds the change.
func TestSavingANoteAgainWritesTheTypeItNowCarries(t *testing.T) {
	t.Parallel()
	db := openDB(t)
	saveTypedNote(t, db, getFirstVault(), "mixed/mammals.md", "Mammals", domain.TypeNote)
	saveTypedNote(t, db, getFirstVault(), "mixed/mammals.md", "Mammals", sampleType)

	target, err := db.Notes().Queries().GetTypes(t.Context(), getFirstVault().ID, []string{"mixed/mammals.md"})
	if err != nil {
		t.Fatal(err)
	}
	if target["mixed/mammals.md"] != sampleType {
		t.Errorf("the index calls it %q, want %q", target["mixed/mammals.md"], sampleType)
	}
}
