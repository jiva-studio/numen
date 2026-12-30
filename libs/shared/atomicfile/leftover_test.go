package atomicfile

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func TestRemoveLeftoverDeletesTheCopyOfAWriteThatDidNotFinish(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{".Nile.md.2718281828": "Half of a sa", ".Nile.md.draft": "a hidden draft"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root := openTestRoot(t, dir)

	for _, name := range []string{".Nile.md.2718281828", ".Nile.md.draft"} {
		if err := RemoveLeftover(root, name); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, ".Nile.md.2718281828")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the copy a write left is still there (%v)", err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".Nile.md.draft")); err != nil {
		t.Errorf("a file that is no copy was removed: %v", err)
	}
}

func TestGetTempTargetReadsTheTargetOfACopy(t *testing.T) {
	file, name, err := createTempFile(openTestRoot(t, t.TempDir()), ".", getTempPattern("Nile.md"), 0o600, getRandomSuffix)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if target, ok := GetTempTarget(name); !ok || target != "Nile.md" {
		t.Errorf("%s, the name of a copy, gives the target %q (%v)", name, target, ok)
	}
	for _, other := range []string{"Nile.md", ".Nile.md", ".Nile.md.draft", ".2718281828", "Nile.md.2718281828", ".Nile.md.99999999999"} {
		if _, ok := GetTempTarget(other); ok {
			t.Errorf("%s is taken for the name of a copy", other)
		}
	}
}

func TestGetTempTargetAcceptsASingleLetterAndTheLargestSuffix(t *testing.T) {
	for _, name := range []string{".a.0", ".a.4294967295"} {
		if target, ok := GetTempTarget(name); !ok || target != "a" {
			t.Errorf("%s gives the target %q (%v), want a", name, target, ok)
		}
	}
	for _, name := range []string{"..1", ".a.", ".a.4294967296"} {
		if _, ok := GetTempTarget(name); ok {
			t.Errorf("%s is taken for the name of a copy", name)
		}
	}
}

func TestRemoveLeftoverKeepsFoldersAndAcceptsAnAbsentCopy(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	if err := root.Mkdir("archive", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := root.Mkdir("archive/.Nile.md.1", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"archive/.Nile.md.1", "archive/.Nile.md.2"} {
		if err := RemoveLeftover(root, name); err != nil {
			t.Errorf("remove %s returned %v", name, err)
		}
	}
	if _, err := root.Stat("archive/.Nile.md.1"); err != nil {
		t.Errorf("the folder was removed: %v", err)
	}
}

func TestRemoveLeftoverReportsAClosedRoot(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if err := RemoveLeftover(root, ".Nile.md.1"); !errors.Is(err, os.ErrClosed) {
		t.Errorf("remove returned %v, want os.ErrClosed", err)
	}
}
