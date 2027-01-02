package vaultwriter

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"
)

func TestATargetOutsideTheRootHasNoRelativeName(t *testing.T) {
	root := t.TempDir()
	for _, target := range []string{filepath.Dir(root), filepath.Join(filepath.Dir(root), "other.md")} {
		if _, err := getRelativeName(root, target); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("the name of %s returned %v, want ErrOutside", target, err)
		}
	}
}

func TestOnlyTheServiceFolderAndTheTrashAreOurs(t *testing.T) {
	writer, err := OpenForWriting(t.TempDir(), vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		".numen/state.json": true, ".trash/old.md": true, ".TRASH/sub/old.md": true, "notes/a.md": false,
	} {
		if got := writer.isOurs(path); got != want {
			t.Errorf("isOurs(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestCreateRejectsInvalidParentsAndCanceledRequests(t *testing.T) {
	dir := t.TempDir()
	v := domain.Vault{Path: dir}
	writers := VaultWriters{}
	writer, err := writers.Open(v)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := writer.Create(ctx, "note.md", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("create note: %v, want cancellation", err)
	}
	if err := writers.CreateFile(ctx, v, "file.bin", nil); !errors.Is(err, context.Canceled) {
		t.Errorf("create file: %v, want cancellation", err)
	}
	if err := writer.Create(t.Context(), "file.bin", nil); !errors.Is(err, edit.ErrNotANote) {
		t.Errorf("create a non-note: %v, want ErrNotANote", err)
	}
	if err := writers.CreateFile(t.Context(), v, "../outside", nil); !errors.Is(err, vault.ErrOutside) {
		t.Errorf("create outside: %v, want ErrOutside", err)
	}
	if err := writer.Create(t.Context(), "note.md", nil); err != nil {
		t.Fatal(err)
	}
	if err := writer.Create(t.Context(), "note.md/child.md", nil); err == nil {
		t.Error("created a child of a regular file")
	}
}

func TestWriteChecksPreserveFileErrorsAndCancellation(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	const name = "note.md"
	if err := root.WriteFile(name, []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	baseline := domain.FileStat{Hash: domain.HashContent([]byte("text"))}
	if _, err := isStale(ctx, root, name, baseline); !errors.Is(err, context.Canceled) {
		t.Errorf("check canceled read: %v", err)
	}
	if err := checkReplaceBaseline(ctx, root, name, name, baseline); !errors.Is(err, context.Canceled) {
		t.Errorf("check canceled replacement: %v", err)
	}
	if _, err := getWriteMode(ctx, root, name, name, baseline); !errors.Is(err, context.Canceled) {
		t.Errorf("check canceled write: %v", err)
	}
	if err := checkMoveHash(ctx, root, name, name, baseline.Hash); !errors.Is(err, context.Canceled) {
		t.Errorf("check canceled move: %v", err)
	}
	if err := checkMoveHash(t.Context(), root, "missing", "missing", baseline.Hash); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("check missing file: %v", err)
	}
	if err := checkImportTarget(root, "note.md/child", "note.md/child"); err == nil {
		t.Error("accepted a file as the parent of an import")
	}
}
