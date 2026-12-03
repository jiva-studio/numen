package file_test

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

func TestATextFileIsReadWithTheHashOfItsBytes(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\r\nBread\r\n"})
	u := file.NewReadText(vaultreader.Readers{}, vaultwriter.VaultWriters{})

	read, err := u.Execute(t.Context(), v, "lists/todo.txt")
	if err != nil {
		t.Fatal(err)
	}

	if string(read.Content) != "Milk\r\nBread\r\n" {
		t.Errorf("read %q, want the bytes as they are on disk", read.Content)
	}
	if read.Stat.Path != "lists/todo.txt" || read.Stat.Hash != domain.HashContent([]byte("Milk\r\nBread\r\n")) {
		t.Errorf("read with the stat %+v", read.Stat)
	}
}

func TestATextFileThatIsNotUTF8IsNotRead(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Caf\xe9\n"})
	u := file.NewReadText(vaultreader.Readers{}, vaultwriter.VaultWriters{})

	_, err := u.Execute(t.Context(), v, "lists/todo.txt")

	if !errors.Is(err, vault.ErrNotText) {
		t.Errorf("a file that is not UTF-8 was read with %v, want vault.ErrNotText", err)
	}
}

func TestATextFileOverTheLimitIsNotRead(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	big, err := os.Create(filepath.Join(v.Path, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if err := big.Truncate(vault.DefaultMaxNoteBytes + 1); err != nil {
		t.Fatal(err)
	}
	if err := big.Close(); err != nil {
		t.Fatal(err)
	}
	u := file.NewReadText(vaultreader.Readers{}, vaultwriter.VaultWriters{})

	_, err = u.Execute(t.Context(), v, "log.txt")

	if !errors.Is(err, edit.ErrTooLarge) {
		t.Errorf("a file over the limit was read with %v, want edit.ErrTooLarge", err)
	}
}

func TestATextFileThatIsNotThereIsNotRead(t *testing.T) {
	v := vaulttest.NewVault(t, nil)
	u := file.NewReadText(vaultreader.Readers{}, vaultwriter.VaultWriters{})

	_, err := u.Execute(t.Context(), v, "lists/gone.txt")

	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file that is not there was read with %v, want fs.ErrNotExist", err)
	}
}

func TestWriteFileAcceptsTheStatOfAReadTextFile(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\n"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	var indexed []string
	index := func(_ context.Context, _ domain.Vault, paths []string) error {
		indexed = append(indexed, paths...)
		return nil
	}
	read, err := file.NewReadText(vaultreader.Readers{}, writers).Execute(t.Context(), v, "lists/todo.txt")
	if err != nil {
		t.Fatal(err)
	}

	written, err := file.NewWriteFile(writers, index).Execute(t.Context(), v, "lists/todo.txt", []byte("Milk\nBread\n"), read.Stat)
	if err != nil {
		t.Fatalf("writing a text file over what was read: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(v.Path, "lists", "todo.txt"))
	if err != nil || string(raw) != "Milk\nBread\n" {
		t.Errorf("the file holds %q (%v)", raw, err)
	}
	if written.Hash != domain.HashContent([]byte("Milk\nBread\n")) {
		t.Errorf("the write answered %+v, want the hash of the bytes written", written)
	}
	if len(indexed) != 1 || indexed[0] != "lists/todo.txt" {
		t.Errorf("indexed paths %v, want [lists/todo.txt]", indexed)
	}
}

func TestAFileWrittenAndNotIndexedIsWrittenAndSaysSo(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"lists/todo.txt": "Milk\n"})
	writers := vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}
	broken := errors.New("the index is closed")
	read, err := file.NewReadText(vaultreader.Readers{}, writers).Execute(t.Context(), v, "lists/todo.txt")
	if err != nil {
		t.Fatal(err)
	}

	written, err := file.NewWriteFile(writers, func(context.Context, domain.Vault, []string) error { return broken }).
		Execute(t.Context(), v, "lists/todo.txt", []byte("Milk\nBread\n"), read.Stat)

	if !errors.Is(err, edit.ErrIndexOutdated) || !errors.Is(err, broken) || !written.IndexOutdated {
		t.Errorf("got %+v and %v, want the stat, the flag and an error that wraps ErrIndexOutdated", written, err)
	}
	if written.Hash != domain.HashContent([]byte("Milk\nBread\n")) {
		t.Errorf("the write answered %+v, want the hash of the bytes written", written)
	}
}
