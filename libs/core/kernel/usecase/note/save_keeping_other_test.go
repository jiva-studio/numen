package note_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/text/unicode/norm"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/note"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

const (
	listPath = "Shopping list.md"
	copyPath = "Shopping list (conflict 2026-03-02).md"
	nextCopy = "Shopping list (conflict 2026-03-02 2).md"
)

func (c changeFixture) writeElsewhere(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(c.vault.Path, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (c changeFixture) checkFiles(t *testing.T, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(c.vault.Path)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".md") {
			names = append(names, entry.Name())
		}
	}
	if len(names) != len(want) {
		t.Errorf("the vault has the notes %q, want %d of them", names, len(want))
	}
	for name, content := range want {
		if !slices.Contains(names, name) {
			t.Errorf("the vault has the notes %q, want also %q", names, name)
			continue
		}
		if got := c.read(t, name); got != content {
			t.Errorf("%s has %q, want %q", name, got, content)
		}
	}
}

func (c changeFixture) newWriteWith(readers vaultport.VaultReaders, writers note.NoteWriter) note.Write {
	return note.NewWrite(readers, writers, c.index, testsupport.NewClock(), testsupport.NewEntropy(), nil)
}

func newWriters() vaultwriter.VaultWriters {
	return vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
}

// changingWriters changes the vault or fails where another program or a full disk does it: around a call of the writer.
type changingWriters struct {
	vaultwriter.VaultWriters
	beforeWrite func()
	createErr   error
	writeErr    error
}

func (w *changingWriters) OpenNoteWriter(v domain.Vault) (vaultport.NoteWriter, error) {
	writer, err := w.VaultWriters.OpenNoteWriter(v)
	return changingWriter{NoteWriter: writer, outside: w}, err
}

type changingWriter struct {
	vaultport.NoteWriter
	outside *changingWriters
}

func (w changingWriter) Create(ctx context.Context, path string, content []byte) error {
	if w.outside.createErr != nil {
		return w.outside.createErr
	}
	if path == listPath && w.outside.beforeWrite != nil {
		w.outside.beforeWrite()
	}
	return w.NoteWriter.Create(ctx, path, content)
}

func (w changingWriter) Write(
	ctx context.Context, path string, content []byte, stat domain.FileStat,
) (vaultdomain.WriteResult, error) {
	if w.outside.writeErr != nil {
		return vaultdomain.WriteResult{}, w.outside.writeErr
	}
	if w.outside.beforeWrite != nil {
		w.outside.beforeWrite()
	}
	return w.NoteWriter.Write(ctx, path, content, stat)
}

func TestSaveKeepingOther_KeepsBothTextsOfANoteThatChanged(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "---\nid: 01K5QF7T4ZPWY6X0N3EV8HMJRC\n---\noat milk\n")

	saved, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline)
	if err != nil {
		t.Fatal(err)
	}

	mine := "---\nid: 01K5QF7T4ZPWY6X0N3EV8HMJRC\n---\nmilk, eggs\n"
	c.checkFiles(t, map[string]string{
		listPath: mine,
		copyPath: "---\nid: 01K5QF7T4ZPWY6X0N3EV8HMJRC\n---\noat milk\n",
	})
	if saved.Path != listPath || saved.Hash != domain.HashContent([]byte(mine)) {
		t.Errorf("the save returned %+v, want the state of the note", saved.FileStat)
	}
	indexed, err := c.db.Notes().Queries().GetNotes(t.Context(), c.vault.ID, []string{listPath, copyPath})
	if err != nil {
		t.Fatal(err)
	}
	if len(indexed) != 2 {
		t.Errorf("the index has %v, want the note and its copy", indexed)
	}
}

func TestSaveKeepingOther_MakesNoCopyOfATextThatIsNoOtherVersion(t *testing.T) {
	t.Parallel()
	for name, one := range map[string]struct {
		before, elsewhere, body, want string
	}{
		"unchanged":                        {"milk\n", "milk\n", "milk, eggs", "milk, eggs\n"},
		"the same text":                    {"milk\n", "milk, eggs\n", "milk, eggs\n", "milk, eggs\n"},
		"the same text with no line break": {"milk\n", "milk, eggs", "milk, eggs\n", "milk, eggs\n"},
		"the same text with other breaks":  {"milk\n", "milk\r\neggs\r\n", "milk\neggs", "milk\r\neggs\r\n"},
		"only the properties":              {"milk\n", "---\ntags: [food]\n---\nmilk\n", "eggs", "---\ntags: [food]\n---\neggs\n"},
		"only the last line break":         {"milk\n", "milk", "eggs", "eggs\n"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, map[string]string{listPath: one.before})
			baseline := c.openNote(t, listPath)
			c.writeElsewhere(t, listPath, one.elsewhere)

			if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, one.body, baseline); err != nil {
				t.Fatal(err)
			}

			c.checkFiles(t, map[string]string{listPath: one.want})
		})
	}
}

// The window counts a text it saved without a line break at the end as the text of the note, and a link another program
// writes into the frontmatter changes the hash of the file.
func TestSaveKeepingOther_MakesNoCopyOfItsOwnTextAfterTheFrontmatterChanged(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	saved, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", c.openNote(t, listPath))
	if err != nil {
		t.Fatal(err)
	}
	c.writeElsewhere(t, listPath, "---\ntags: [food]\n---\nmilk, eggs\n")

	baseline := &edit.Baseline{Prose: "milk, eggs", FileStat: saved.FileStat}
	if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs, tea", baseline); err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "---\ntags: [food]\n---\nmilk, eggs, tea\n"})
}

func TestSaveKeepingOther_RepeatedWithTheSameTextMakesOneCopy(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")

	for range 2 {
		if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline); err != nil {
			t.Fatal(err)
		}
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n"})
}

func TestSaveKeepingOther_NumbersTheCopiesOfOneDay(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)

	for _, elsewhere := range []string{"oat milk\n", "soy milk\n", "oat milk\n"} {
		c.writeElsewhere(t, listPath, elsewhere)
		saved, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs\n", baseline)
		if err != nil {
			t.Fatal(err)
		}
		baseline = &edit.Baseline{Prose: "milk, eggs\n", FileStat: saved.FileStat}
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n", nextCopy: "soy milk\n"})
}

func TestSaveKeepingOther_WithNoBaselineKeepsTheNoteItFinds(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})

	if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "eggs", nil); err != nil {
		t.Fatal(err)
	}
	if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, "Cooking.md", "salt", nil); err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "eggs\n", copyPath: "milk\n", "Cooking.md": "salt\n"})
}

func TestSaveKeepingOther_DoesNotMakeARemovedNoteAgain(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	if err := os.Remove(filepath.Join(c.vault.Path, listPath)); err != nil {
		t.Fatal(err)
	}

	_, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline)

	if !errors.Is(err, edit.ErrNoNote) || errors.Is(err, edit.ErrStale) {
		t.Errorf("error = %v, want the error of a missing note", err)
	}
	c.checkFiles(t, nil)
}

func TestSaveKeepingOther_KeepsAVersionThatArrivesDuringTheSave(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")
	writers := &changingWriters{VaultWriters: newWriters()}
	writers.beforeWrite = func() {
		writers.beforeWrite = nil
		c.writeElsewhere(t, listPath, "soy milk\n")
	}

	if _, err := c.newWriteWith(vaultreader.Readers{}, writers).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", baseline,
	); err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n", nextCopy: "soy milk\n"})
}

func TestSaveKeepingOther_KeepsAChangeThatArrivesDuringTheSaveOfAnUnchangedNote(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	writers := &changingWriters{VaultWriters: newWriters()}
	writers.beforeWrite = func() {
		writers.beforeWrite = nil
		c.writeElsewhere(t, listPath, "oat milk\n")
	}

	if _, err := c.newWriteWith(vaultreader.Readers{}, writers).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", baseline,
	); err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n"})
}

func TestSaveKeepingOther_MakesNoEmptyCopyOfANoteRemovedDuringTheSave(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	readers := watchedReaders{inner: vaultreader.Readers{}, stat: func(path string) {
		if err := os.Remove(filepath.Join(c.vault.Path, path)); err != nil && !errors.Is(err, os.ErrNotExist) {
			t.Error(err)
		}
	}}

	_, err := c.newWriteWith(readers, newWriters()).SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline)

	if !errors.Is(err, edit.ErrNoNote) {
		t.Errorf("error = %v, want the error of a missing note", err)
	}
	c.checkFiles(t, nil)
}

func TestSaveKeepingOther_KeepsANoteCreatedDuringTheSave(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	isCreated := false
	readers := watchedReaders{inner: vaultreader.Readers{}, stat: func(path string) {
		if !isCreated {
			isCreated = true
			c.writeElsewhere(t, path, "oat milk\n")
		}
	}}

	if _, err := c.newWriteWith(readers, newWriters()).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", nil,
	); err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n"})
}

func TestSaveKeepingOther_KeepsANoteCreatedRightBeforeTheWrite(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)
	isCreated := false
	writers := &changingWriters{VaultWriters: newWriters(), beforeWrite: func() {
		if !isCreated {
			isCreated = true
			c.writeElsewhere(t, listPath, "oat milk\n")
		}
	}}

	saved, err := c.newWriteWith(vaultreader.Readers{}, writers).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", nil,
	)
	if err != nil {
		t.Fatal(err)
	}

	c.checkFiles(t, map[string]string{listPath: "milk, eggs\n", copyPath: "oat milk\n"})
	if saved.Hash != domain.HashContent([]byte("milk, eggs\n")) {
		t.Errorf("the save returned %+v, want the state of the note", saved.FileStat)
	}
}

func TestSaveKeepingOther_ReturnsTheStateOfANoteItCreates(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, nil)

	saved, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk", nil)
	if err != nil {
		t.Fatal(err)
	}

	content := []byte("milk\n")
	c.checkFiles(t, map[string]string{listPath: string(content)})
	if saved.Path != listPath || saved.Size != int64(len(content)) || saved.Hash != domain.HashContent(content) {
		t.Errorf("the save returned %+v, want the state of the note", saved.FileStat)
	}
}

func TestSaveKeepingOther_StopsOnANoteThatChangesAtEveryAttempt(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	text := "oat milk"
	writers := &changingWriters{VaultWriters: newWriters()}
	writers.beforeWrite = func() {
		text += "!"
		c.writeElsewhere(t, listPath, text)
	}

	_, err := c.newWriteWith(vaultreader.Readers{}, writers).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", baseline,
	)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("error = %v, want the error of a changed note", err)
	}
	c.checkFiles(t, map[string]string{
		listPath: "oat milk!!!!", copyPath: "oat milk!", nextCopy: "oat milk!!",
		"Shopping list (conflict 2026-03-02 3).md": "oat milk!!!",
	})
}

func TestSaveKeepingOther_DoesNotChangeTheNoteWhenTheCopyCannotBeCreated(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")
	writers := &changingWriters{VaultWriters: newWriters(), createErr: syscall.ENOSPC}

	_, err := c.newWriteWith(vaultreader.Readers{}, writers).SaveKeepingOther(
		t.Context(), c.vault, listPath, "milk, eggs", baseline,
	)

	if !errors.Is(err, syscall.ENOSPC) {
		t.Errorf("error = %v, want the error of the full disk", err)
	}
	c.checkFiles(t, map[string]string{listPath: "oat milk\n"})
}

func TestSaveKeepingOther_UsesTheCopyOfASaveThatStoppedBeforeTheNote(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")
	writers := &changingWriters{VaultWriters: newWriters(), writeErr: syscall.EIO}
	writing := c.newWriteWith(vaultreader.Readers{}, writers)

	if _, err := writing.SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline); !errors.Is(err, syscall.EIO) {
		t.Fatalf("error = %v, want the error of the disk", err)
	}
	c.checkFiles(t, map[string]string{listPath: "oat milk\n", copyPath: "oat milk\n"})

	writers.writeErr = nil
	if _, err := writing.SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs, tea", baseline); err != nil {
		t.Fatal(err)
	}
	c.checkFiles(t, map[string]string{listPath: "milk, eggs, tea\n", copyPath: "oat milk\n"})
}

func TestSaveKeepingOther_DoesNotChangeTheNoteWhenEveryNameOfTheDayIsUsed(t *testing.T) {
	t.Parallel()
	taken := map[string]string{listPath: "milk\n"}
	for number := 1; number <= 100; number++ {
		name, _ := domain.GetConflictCopyPath(listPath, testsupport.GetEpoch(), number)
		taken[name] = "tea\n"
	}
	c := openChangeFixture(t, taken)
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")
	taken[listPath] = "oat milk\n"

	_, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, "milk, eggs", baseline)

	if !errors.Is(err, domain.ErrNoFreeName) || !errors.Is(err, edit.ErrStale) {
		t.Errorf("error = %v, want no free name for the copy", err)
	}
	c.checkFiles(t, taken)
}

func TestSaveKeepingOther_MakesNoCopyForATextItCannotSave(t *testing.T) {
	t.Parallel()
	unclosed := "---\ntitle: List\n"
	for name, one := range map[string]struct {
		elsewhere, body string
		want            error
	}{
		"a text that starts like frontmatter": {"oat milk\n", "---\nmilk", edit.ErrBodyUnwritable},
		"a text over the limit":               {"oat milk\n", strings.Repeat("x", edit.MaxBytes+1), edit.ErrTooLarge},
		"a note with unclosed frontmatter":    {unclosed, "milk, eggs", edit.ErrUnterminated},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
			baseline := c.openNote(t, listPath)
			c.writeElsewhere(t, listPath, one.elsewhere)

			_, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, listPath, one.body, baseline)

			if !errors.Is(err, one.want) {
				t.Errorf("error = %v, want %v", err, one.want)
			}
			c.checkFiles(t, map[string]string{listPath: one.elsewhere})
		})
	}
}

func TestSaveKeepingOther_IsRefusedInAReadOnlyVault(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")

	_, err := c.newWrite().SaveKeepingOther(t.Context(), c.managedVault(), listPath, "milk, eggs", baseline)

	if !errors.Is(err, vaultdomain.ErrReadOnly) {
		t.Errorf("error = %v, want the error of a read-only vault", err)
	}
	c.checkFiles(t, map[string]string{listPath: "oat milk\n"})
}

func TestSaveKeepingOther_DoesNotChangeANoteWithoutWritePermission(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	c.writeElsewhere(t, listPath, "oat milk\n")
	if err := os.Chmod(filepath.Join(c.vault.Path, listPath), 0o444); err != nil {
		t.Fatal(err)
	}

	for range 2 {
		if _, err := c.newWrite().SaveKeepingOther(
			t.Context(), c.vault, listPath, "milk, eggs", baseline,
		); !errors.Is(err, os.ErrPermission) {
			t.Errorf("error = %v, want the error of a file that cannot be written", err)
		}
	}

	c.checkFiles(t, map[string]string{listPath: "oat milk\n", copyPath: "oat milk\n"})
}

func TestSaveKeepingOther_CreatesTheCopyInTheFolderOfTheNote(t *testing.T) {
	t.Parallel()
	folder := norm.NFD.String("Café")
	path := folder + "/" + listPath
	c := openChangeFixture(t, map[string]string{path: "milk\n"})
	baseline := c.openNote(t, path)
	c.writeElsewhere(t, path, "oat milk\n")

	if _, err := c.newWrite().SaveKeepingOther(t.Context(), c.vault, path, "milk, eggs", baseline); err != nil {
		t.Fatal(err)
	}

	if got := c.read(t, folder+"/"+copyPath); got != "oat milk\n" {
		t.Errorf("the copy has %q, want the other version", got)
	}
	folders, err := filepath.Glob(filepath.Join(c.vault.Path, "Caf*"))
	if err != nil || len(folders) != 1 {
		t.Errorf("the vault has the folders %q, %v, want the one of the note", folders, err)
	}
}

func TestSaveKeepingOther_KeepsTheTextsOfTwoSavesAtOnce(t *testing.T) {
	t.Parallel()
	c := openChangeFixture(t, map[string]string{listPath: "milk\n"})
	baseline := c.openNote(t, listPath)
	writing := c.newWrite()
	bodies := []string{"milk, eggs\n", "milk, tea\n"}
	saved := make(chan error, len(bodies))
	for _, body := range bodies {
		go func() {
			_, err := writing.SaveKeepingOther(t.Context(), c.vault, listPath, body, baseline)
			saved <- err
		}()
	}
	for range bodies {
		if err := <-saved; err != nil {
			t.Fatal(err)
		}
	}

	texts := []string{c.read(t, listPath), c.read(t, copyPath)}
	slices.Sort(texts)
	if !slices.Equal(texts, bodies) {
		t.Errorf("the note and its copy have %q, want both saved texts", texts)
	}
}
