package atomicfile

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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

func TestRemoveLeftoverKeepsTheCopyAWriteIsFilling(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	isKept := false
	from := readerFunc(func([]byte) (int, error) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return 0, err
		}
		for _, entry := range entries {
			if !strings.HasPrefix(entry.Name(), ".Nile.md.") {
				continue
			}
			if err := RemoveLeftover(root, entry.Name()); err != nil {
				return 0, err
			}
			_, err := os.Stat(filepath.Join(dir, entry.Name()))
			isKept = err == nil
		}
		return 0, io.EOF
	})

	if _, err := replace(root, "Nile.md", from, 0o644, root.Rename, (*os.File).Sync); err != nil {
		t.Fatal(err)
	}
	if !isKept {
		t.Error("the copy a write was filling was removed")
	}
}

type readerFunc func([]byte) (int, error)

func (read readerFunc) Read(p []byte) (int, error) { return read(p) }

func TestIsTempNameKnowsTheNameOfACopy(t *testing.T) {
	file, name, err := createTempFile(openTestRoot(t, t.TempDir()), ".", getTempPattern("Nile.md"), getRandomSuffix)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if !isTempName(name) {
		t.Errorf("%s, the name of a copy, is not known as one", name)
	}
	for _, other := range []string{"Nile.md", ".Nile.md", ".Nile.md.draft", ".2718281828", "Nile.md.2718281828", ".Nile.md.99999999999"} {
		if isTempName(other) {
			t.Errorf("%s is taken for the name of a copy", other)
		}
	}
}
