package atomicfile_test

import (
	"errors"
	"io/fs"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

func TestRemoveEmptyFolderRemovesOnlyAnEmptyDirectory(t *testing.T) {
	root := openRoot(t, t.TempDir())
	if err := root.MkdirAll("archive/2026", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.RemoveEmptyFolder(root, "archive/2026"); err != nil {
		t.Fatal(err)
	}
	if _, err := root.Stat("archive/2026"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("archive/2026 stat returned %v, want no folder", err)
	}
	if err := root.WriteFile("archive/2026", []byte("notes"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"archive/2026", "archive", "archive/2026/June"} {
		if err := atomicfile.RemoveEmptyFolder(root, name); err == nil {
			t.Errorf("removed %s", name)
		}
	}
	if got, err := root.ReadFile("archive/2026"); err != nil || string(got) != "notes" {
		t.Errorf("the file holds %q, %v, want notes", got, err)
	}
}

func TestRemoveEmptyFolderRefusesPathsOutsideTheRoot(t *testing.T) {
	root := openRoot(t, t.TempDir())
	for _, name := range []string{".", "..", "../archive", "archive/.."} {
		if err := atomicfile.RemoveEmptyFolder(root, name); !errors.Is(err, fs.ErrInvalid) {
			t.Errorf("remove %q returned %v, want fs.ErrInvalid", name, err)
		}
	}
}
