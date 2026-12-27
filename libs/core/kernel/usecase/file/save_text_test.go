package file_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

const (
	listPath     = "lists/list.txt"
	listCopy     = "lists/list (conflict 2026-03-02).txt"
	nextListCopy = "lists/list (conflict 2026-03-02 2).txt"
)

// interruptedWriters runs beforeWrite before each write and beforeCreate before each new file, where another program
// can change the vault.
type interruptedWriters struct {
	vaultwriter.VaultWriters
	beforeWrite  func()
	beforeCreate func(path string) error
}

func (w interruptedWriters) OpenFileWriter(v domain.Vault) (vaultport.FileWriter, error) {
	if w.beforeWrite != nil {
		w.beforeWrite()
	}
	return w.VaultWriters.OpenFileWriter(v)
}

func (w interruptedWriters) CreateFile(ctx context.Context, v domain.Vault, path string, content []byte) error {
	if w.beforeCreate != nil {
		if err := w.beforeCreate(path); err != nil {
			return err
		}
	}
	return w.VaultWriters.CreateFile(ctx, v, path, content)
}

type savedList struct {
	vault   domain.Vault
	read    *file.ReadFile
	writers interruptedWriters
	indexed []string
}

func newSavedList(t *testing.T, files map[string]string) *savedList {
	t.Helper()
	writers := interruptedWriters{VaultWriters: vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}}
	return &savedList{vault: vaulttest.NewVault(t, files), read: file.NewReadFile(vaultreader.Readers{}, writers), writers: writers}
}

func (l *savedList) save(t *testing.T, text string, baseline domain.FileStat) (file.WriteResult, error) {
	t.Helper()
	index := func(_ context.Context, _ domain.Vault, paths []string) error {
		l.indexed = append(l.indexed, paths...)
		return nil
	}
	return file.NewSaveText(l.read, l.writers, index, testsupport.NewClock(), nil).Execute(t.Context(), l.vault, listPath, text, baseline)
}

func (l *savedList) getStat(t *testing.T) domain.FileStat {
	t.Helper()
	read, err := l.read.Execute(t.Context(), l.vault, listPath)
	if err != nil {
		t.Fatal(err)
	}
	return read.Stat
}

func (l *savedList) writeElsewhere(t *testing.T, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(l.vault.Path, listPath), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (l *savedList) removeElsewhere(t *testing.T) {
	t.Helper()
	if err := os.Remove(filepath.Join(l.vault.Path, listPath)); err != nil {
		t.Fatal(err)
	}
}

func (l *savedList) checkFiles(t *testing.T, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(l.vault.Path, "lists"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Errorf("the folder has %v, want %d files", entries, len(want))
	}
	for path, text := range want {
		got, err := os.ReadFile(filepath.Join(l.vault.Path, path))
		if err != nil || string(got) != text {
			t.Errorf("%s has %q (%v), want %q", path, got, err, text)
		}
	}
}

func TestSaveText_WritesAFileThatDidNotChange(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})

	saved, err := list.save(t, "milk\nbread\n", list.getStat(t))
	if err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "milk\nbread\n"})
	if saved.Hash != list.getStat(t).Hash {
		t.Errorf("the save returned the hash %q of another text", saved.Hash)
	}
}

func TestSaveText_KeepsTheVersionOfAnotherProgramInACopy(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.writeElsewhere(t, "tea\n")

	if _, err := list.save(t, "bread\n", baseline); err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "bread\n", listCopy: "tea\n"})
	if !slices.Contains(list.indexed, listPath) || !slices.Contains(list.indexed, listCopy) {
		t.Errorf("the index was updated for %q, want the file and its copy", list.indexed)
	}
}

func TestSaveText_KeepsAVersionThatIsNotText(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.writeElsewhere(t, "caf\xe9")

	if _, err := list.save(t, "bread\n", baseline); err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "bread\n", listCopy: "caf\xe9"})
}

func TestSaveText_MakesNoCopyOfTheSameText(t *testing.T) {
	for name, found := range map[string]string{"equal": "bread\n", "without the last line break": "bread"} {
		t.Run(name, func(t *testing.T) {
			list := newSavedList(t, map[string]string{listPath: "milk\n"})
			baseline := list.getStat(t)
			list.writeElsewhere(t, found)

			saved, err := list.save(t, "bread\n", baseline)
			if err != nil {
				t.Fatal(err)
			}

			list.checkFiles(t, map[string]string{listPath: "bread\n"})
			if saved.Hash != domain.HashContent([]byte("bread\n")) {
				t.Errorf("the save returned the hash %q of another text", saved.Hash)
			}
		})
	}
}

func TestSaveText_WithNoBaselineKeepsTheFileItFinds(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "tea\n"})

	if _, err := list.save(t, "bread\n", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "bread\n", listCopy: "tea\n"})
}

func TestSaveText_MakesAMissingFileOnlyWithNoBaseline(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.removeElsewhere(t)

	_, err := list.save(t, "bread\n", baseline)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the save of a removed file returned %v", err)
	}
	list.checkFiles(t, nil)

	saved, err := list.save(t, "bread\n", domain.FileStat{})
	if err != nil {
		t.Fatal(err)
	}
	list.checkFiles(t, map[string]string{listPath: "bread\n"})
	if saved.Hash != list.getStat(t).Hash || !slices.Contains(list.indexed, listPath) {
		t.Errorf("the save returned %v and updated the index for %q", saved, list.indexed)
	}
}

func TestSaveText_KeepsAFileCreatedDuringTheSave(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	list.removeElsewhere(t)
	list.writers.beforeCreate = func(path string) error {
		if path == listPath {
			list.writeElsewhere(t, "tea\n")
		}
		return nil
	}

	if _, err := list.save(t, "bread\n", domain.FileStat{}); err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "bread\n", listCopy: "tea\n"})
}

func TestSaveText_KeepsEveryVersionThatArrivesDuringTheSave(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.writeElsewhere(t, "tea\n")
	arriving := []string{"eggs\n"}
	list.writers.beforeWrite = func() {
		if len(arriving) > 0 {
			list.writeElsewhere(t, arriving[0])
			arriving = arriving[1:]
		}
	}

	if _, err := list.save(t, "bread\n", baseline); err != nil {
		t.Fatal(err)
	}

	list.checkFiles(t, map[string]string{listPath: "bread\n", listCopy: "tea\n", nextListCopy: "eggs\n"})
}

func TestSaveText_StopsOnAFileThatChangesAtEveryAttempt(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	version := "tea"
	list.writers.beforeWrite = func() {
		version += "!"
		list.writeElsewhere(t, version)
	}

	_, err := list.save(t, "bread\n", baseline)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("the save returned %v", err)
	}
	got, err := os.ReadFile(filepath.Join(list.vault.Path, listPath))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != version {
		t.Errorf("the file has %q, want the last version %q", got, version)
	}
}

func TestSaveText_DoesNotChangeTheFileWhenTheCopyCannotBeCreated(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.writeElsewhere(t, "tea\n")
	full := errors.New("the disk is full")
	list.writers.beforeCreate = func(string) error { return full }

	_, err := list.save(t, "bread\n", baseline)

	if !errors.Is(err, full) {
		t.Errorf("the save returned %v", err)
	}
	list.checkFiles(t, map[string]string{listPath: "tea\n"})
}

func TestSaveText_IsRefusedInAReadOnlyVault(t *testing.T) {
	list := newSavedList(t, map[string]string{listPath: "milk\n"})
	baseline := list.getStat(t)
	list.vault.ManagedBy = managingPlugin

	_, err := list.save(t, "bread\n", baseline)

	if !errors.Is(err, vault.ErrReadOnly) {
		t.Errorf("the save returned %v", err)
	}
	list.checkFiles(t, map[string]string{listPath: "milk\n"})
}
