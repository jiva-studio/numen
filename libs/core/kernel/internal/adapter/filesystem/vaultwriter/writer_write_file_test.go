package vaultwriter_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func readDisk(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestWriteFileWritesATextFile(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\r\nBread\r\n"})
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	read := domain.FileStat{Path: "lists/todo.txt", Hash: domain.HashContent([]byte("Milk\r\nBread\r\n"))}

	written, err := writer.WriteFile(t.Context(), "lists/todo.txt", []byte("Milk\r\nBread\r\nEggs\r\n"), read)
	if err != nil {
		t.Fatalf("writing a text file over what was read: %v", err)
	}

	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\r\nBread\r\nEggs\r\n" {
		t.Errorf("the file holds %q", got)
	}
	if written.Stat.Hash != domain.HashContent([]byte("Milk\r\nBread\r\nEggs\r\n")) {
		t.Errorf("the write answered the hash %q, want the hash of the bytes written", written.Stat.Hash)
	}
}

func TestWriteFileWithAStaleBaselineWritesNothing(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\n"})
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	read := domain.FileStat{Path: "lists/todo.txt", Hash: domain.HashContent([]byte("Milk\n"))}
	if err := os.WriteFile(filepath.Join(v.Path, "lists", "todo.txt"), []byte("Milk\nTea\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err = writer.WriteFile(t.Context(), "lists/todo.txt", []byte("Milk\nBread\n"), read)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("a write over a file changed since it was read gave %v, want edit.ErrStale", err)
	}
	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\nTea\n" {
		t.Errorf("the file holds %q, want what the other program wrote", got)
	}
}

func TestWriteFileOfARemovedFileWithABaselineWritesNothing(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\n"})
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}
	read := domain.FileStat{Path: "lists/todo.txt", Hash: domain.HashContent([]byte("Milk\n"))}
	if err := os.Remove(filepath.Join(v.Path, "lists", "todo.txt")); err != nil {
		t.Fatal(err)
	}

	_, err = writer.WriteFile(t.Context(), "lists/todo.txt", []byte("Milk\nBread\n"), read)

	if !errors.Is(err, edit.ErrStale) {
		t.Errorf("a write over a removed file gave %v, want edit.ErrStale", err)
	}
	if _, statErr := os.Stat(filepath.Join(v.Path, "lists", "todo.txt")); !errors.Is(statErr, os.ErrNotExist) {
		t.Errorf("the removed file was made again: %v", statErr)
	}
}

func TestWriteFileWithNoBaselineMakesTheFile(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := writer.WriteFile(t.Context(), "lists/todo.txt", []byte("Milk\n"), domain.FileStat{}); err != nil {
		t.Fatalf("a write with no baseline: %v", err)
	}

	if got := readDisk(t, v, "lists/todo.txt"); got != "Milk\n" {
		t.Errorf("the file holds %q", got)
	}
}

func TestWriteFileRefusesTheServiceFolder(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	if err := os.MkdirAll(filepath.Join(v.Path, ".numen"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Path, ".numen", "notes.txt"), []byte("kept\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}

	_, err = writer.WriteFile(t.Context(), ".numen/notes.txt", []byte("replaced\n"), domain.FileStat{})

	if err == nil {
		t.Errorf("a file of the service folder was written")
	}
	if got := readDisk(t, v, ".numen/notes.txt"); got != "kept\n" {
		t.Errorf("the service file holds %q", got)
	}
}

func TestWriteFileRefusesAFileTheVaultIgnores(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"scratch.tmp": "kept\n"})
	writers := vaultwriter.VaultWriters{Options: vaultconfig.Options{Ignore: []string{"*.tmp"}}, Locks: vaultwriter.NewLocks()}
	writer, err := writers.OpenFileWriter(v)
	if err != nil {
		t.Fatal(err)
	}

	_, err = writer.WriteFile(t.Context(), "scratch.tmp", []byte("replaced\n"), domain.FileStat{})

	if err == nil {
		t.Errorf("a file the vault ignores was written")
	}
	if got := readDisk(t, v, "scratch.tmp"); got != "kept\n" {
		t.Errorf("the ignored file holds %q", got)
	}
}

// Writing a note's prose stays limited to notes; only WriteFile writes any visible file.
func TestWriteOfANoteStillRefusesATextFile(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\n"})
	writer, err := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}.OpenNoteWriter(v)
	if err != nil {
		t.Fatal(err)
	}

	_, err = writer.Write(t.Context(), "lists/todo.txt", []byte("Bread\n"), domain.FileStat{})

	if !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("the note writer wrote a text file: %v", err)
	}
}
