package vaultwriter

import (
	"errors"
	"io/fs"
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func openTestRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, root)
	return root
}

func TestAMoveLosingItsSourceBeforeRenameRemovesOnlyItsNewFolders(t *testing.T) {
	root := openTestRoot(t)
	if err := root.Mkdir("archive", 0o755); err != nil {
		t.Fatal(err)
	}
	ends := moveEnds{leaves: "Missing.md", arrives: "archive/2026/June/Missing.md", to: "archive/2026/June/Missing.md"}
	err := renameToTarget(t.Context(), root, ends, true)
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("rename returned %v, want fs.ErrNotExist", err)
	}
	if _, err := root.Stat("archive"); err != nil {
		t.Errorf("the existing archive folder was lost: %v", err)
	}
	if _, err := root.Stat("archive/2026"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("archive/2026 stat returned %v, want no folder", err)
	}
}

func TestMoveParentsRejectAFileAtTheParentPath(t *testing.T) {
	t.Parallel()
	root := openTestRoot(t)
	if err := root.WriteFile("archive", []byte("original"), 0o644); err != nil {
		t.Fatal(err)
	}
	created, err := createMoveParents(root, "archive", "archive/Note.md")
	if !errors.Is(err, vault.ErrAlreadyExists) || len(created) != 0 {
		t.Errorf("createMoveParents returned %v, %v, want a conflict", created, err)
	}
	if content, err := root.ReadFile("archive"); err != nil || string(content) != "original" {
		t.Errorf("archive = %q, %v, want the original file", content, err)
	}
}

func TestMoveRollbackPreservesAReplacementFolder(t *testing.T) {
	t.Parallel()
	root := openTestRoot(t)
	created, err := createMoveParents(root, "archive/June", "archive/June/Note.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Rename("archive/June", "previous"); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir("archive/June", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := removeMoveParents(root, created); err != nil {
		t.Fatal(err)
	}
	if info, err := root.Stat("archive/June"); err != nil || !info.IsDir() {
		t.Errorf("replacement directory stat = %v, %v", info, err)
	}
}

func TestMoveRollbackContinuesAfterAMissingFolder(t *testing.T) {
	t.Parallel()
	root := openTestRoot(t)
	created, err := createMoveParents(root, "archive/June", "archive/June/Note.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Remove("archive/June"); err != nil {
		t.Fatal(err)
	}
	if err := removeMoveParents(root, created); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat("archive"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("archive stat = %v, want fs.ErrNotExist", err)
	}
}
