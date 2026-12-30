package vaultwriter

import (
	"errors"
	"io/fs"
	"os"
	"testing"
)

func TestAMoveLosingItsSourceBeforeRenameRemovesOnlyItsNewFolders(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := root.Mkdir("archive", 0o755); err != nil {
		t.Fatal(err)
	}
	ends := moveEnds{leaves: "Missing.md", arrives: "archive/2026/June/Missing.md", to: "archive/2026/June/Missing.md"}
	err = renameToTarget(t.Context(), root, ends, true)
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
