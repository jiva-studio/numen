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

func refuseCall(string, string) error { return errors.ErrUnsupported }

func getPublishWays(root *os.Root) map[string]publishCalls {
	return map[string]publishCalls{
		"rename": {rename: func(from, to string) error { return renameWithoutReplacing(root, from, to) }, link: refuseCall},
		"link":   {rename: refuseCall, link: root.Link},
		"copy":   {rename: refuseCall, link: refuseCall},
	}
}

func TestEveryWayToPublishCreatesTheFileAndKeepsATakenName(t *testing.T) {
	for _, way := range []string{"rename", "link", "copy"} {
		t.Run(way, func(t *testing.T) {
			dir := t.TempDir()
			root := openTestRoot(t, dir)
			calls := getPublishWays(root)[way]
			if err := create(root, "Ganges.md", strings.NewReader("source"), 0o644, calls, (*os.File).Sync); err != nil {
				t.Fatal(err)
			}
			checkFolder(t, dir, map[string]string{"Ganges.md": "source"})

			// Another program takes the name after it was checked.
			late := io.MultiReader(strings.NewReader("mine"), writeOnRead(filepath.Join(dir, "Nile.md"), "theirs"))
			if err := create(root, "Nile.md", late, 0o644, calls, (*os.File).Sync); !errors.Is(err, fs.ErrExist) {
				t.Errorf("error = %v, want fs.ErrExist", err)
			}
			checkFolder(t, dir, map[string]string{"Ganges.md": "source", "Nile.md": "theirs"})
		})
	}
}

func TestCreateRemovesTheFileWhenTheCopyFails(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	errDisk := errors.New("disk full")
	calls := 0
	failSecondSync := func(*os.File) error {
		calls++
		if calls == 2 {
			return errDisk
		}
		return nil
	}

	err := create(root, "Ganges.md", strings.NewReader("source"), 0o644, getPublishWays(root)["copy"], failSecondSync)

	if !errors.Is(err, errDisk) {
		t.Errorf("error = %v, want %v", err, errDisk)
	}
	checkFolder(t, dir, map[string]string{})
}

type writeOnce func() error

func (write writeOnce) Read([]byte) (int, error) {
	if err := write(); err != nil {
		return 0, err
	}
	return 0, io.EOF
}

func writeOnRead(path, content string) io.Reader {
	return writeOnce(func() error { return os.WriteFile(path, []byte(content), 0o600) })
}

func checkFolder(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != len(want) {
		t.Errorf("the folder has %v, want %d files", entries, len(want))
	}
	for name, content := range want {
		got, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != content {
			t.Errorf("%s has %q, want %q", name, got, content)
		}
	}
}
