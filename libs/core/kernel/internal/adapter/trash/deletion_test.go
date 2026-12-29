package trash

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDeletionDeletesTheFolderWithItsContents(t *testing.T) {
	parent := t.TempDir()
	garden := filepath.Join(parent, "Garden")
	if err := os.MkdirAll(filepath.Join(garden, "Beds"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(garden, "Beds", "Peas.md"), []byte("# Peas"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := (Deletion{}).MoveToTrash(garden); err != nil {
		t.Fatal(err)
	}

	left, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("the parent folder still has %v", left)
	}
}

func TestDeletionReturnsWhyTheFolderStays(t *testing.T) {
	if err := (Deletion{}).MoveToTrash("Garden/."); err == nil {
		t.Error("a path that cannot be deleted returned no error")
	}
}
