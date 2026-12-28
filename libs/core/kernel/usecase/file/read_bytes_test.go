package file_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openReadBytes(t *testing.T, files map[string]string) (*file.ReadBytes, domain.Vault) {
	t.Helper()
	readers := vaultreader.Readers{}
	return file.NewReadBytes(readers, file.NewHashFile(readers, vaultwriter.VaultWriters{})), vaulttest.NewVault(t, files)
}

func TestReadBytesReturnsTheRangeAndTheHashOfTheWholeFile(t *testing.T) {
	u, v := openReadBytes(t, map[string]string{"Maps/Delta.pdf": "0123456789"})

	content, stat, err := u.Execute(t.Context(), v, "Maps/Delta.pdf", 3, 4)

	if err != nil || string(content) != "3456" {
		t.Fatalf("the range was %q (%v), want 3456", content, err)
	}
	if stat.Size != 10 || stat.Hash != domain.HashContent([]byte("0123456789")) || stat.Path != "Maps/Delta.pdf" {
		t.Errorf("the stat was %+v, want the size and the hash of the whole file", stat)
	}
}

func TestReadBytesPastTheEndReturnsWhatTheFileHas(t *testing.T) {
	u, v := openReadBytes(t, map[string]string{"a.bin": "0123456789"})

	past, _, err := u.Execute(t.Context(), v, "a.bin", 8, 100)
	if err != nil || string(past) != "89" {
		t.Errorf("a range past the end was %q (%v), want 89", past, err)
	}
	for _, start := range []int64{10, 11, 1 << 40} {
		got, stat, err := u.Execute(t.Context(), v, "a.bin", start, 4)
		if err != nil || len(got) != 0 || stat.Size != 10 {
			t.Errorf("a start at %d was %q with size %d (%v), want no bytes and the stat", start, got, stat.Size, err)
		}
	}
}

func TestReadBytesRefusesAPathOrARangeOutOfBounds(t *testing.T) {
	u, v := openReadBytes(t, map[string]string{"Maps/Delta.pdf": "x"})
	ctx := t.Context()

	if _, _, err := u.Execute(ctx, v, "Maps", 0, 1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder was read with %v, want fs.ErrNotExist", err)
	}
	if _, _, err := u.Execute(ctx, v, "gone.bin", 0, 1); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a missing file was read with %v, want fs.ErrNotExist", err)
	}
	if _, _, err := u.Execute(ctx, v, "../outside.bin", 0, 1); err == nil {
		t.Error("a path outside the vault was read")
	}
	for _, one := range []struct{ start, length int64 }{{0, 0}, {0, -1}, {-1, 1}, {0, 4<<20 + 1}} {
		if _, _, err := u.Execute(ctx, v, "Maps/Delta.pdf", one.start, one.length); !errors.Is(err, plugin.ErrInvalidRange) {
			t.Errorf("a read of %d bytes from %d was %v, want ErrInvalidRange", one.length, one.start, err)
		}
	}
	if got, _, err := u.Execute(ctx, v, "Maps/Delta.pdf", 0, 4<<20); err != nil || string(got) != "x" {
		t.Errorf("a read of the most bytes was %q (%v)", got, err)
	}
}

func TestReadBytesHashesAChangedFileAgain(t *testing.T) {
	u, v := openReadBytes(t, map[string]string{"a.bin": "first"})
	_, before, err := u.Execute(t.Context(), v, "a.bin", 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(v.Path, "a.bin"), []byte("second one"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, after, err := u.Execute(t.Context(), v, "a.bin", 0, 1)

	if err != nil || before.Hash != domain.HashContent([]byte("first")) || after.Hash != domain.HashContent([]byte("second one")) {
		t.Errorf("the hashes were %q then %q (%v), want those of the content each time", before.Hash, after.Hash, err)
	}
}
