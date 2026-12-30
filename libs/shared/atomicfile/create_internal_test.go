package atomicfile

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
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

func TestCreateRefusesATakenNameBeforeReadingTheSource(t *testing.T) {
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	if err := root.WriteFile("Nile.md", []byte("theirs"), 0o600); err != nil {
		t.Fatal(err)
	}
	source := writeOnce(func() error {
		t.Error("the source was read")
		return nil
	})
	err := Create(t.Context(), root, "Nile.md", source, 0o644)
	var refusal *fs.PathError
	if !errors.Is(err, fs.ErrExist) || !errors.As(err, &refusal) || refusal.Op != "create" || refusal.Path != "Nile.md" {
		t.Errorf("create returned %v, want a create error for the taken name", err)
	}
	checkFolder(t, dir, map[string]string{"Nile.md": "theirs"})
}

func TestCreateReportsAMissingParentBeforeReadingTheSource(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	source := writeOnce(func() error {
		t.Error("the source was read")
		return nil
	})
	if err := Create(t.Context(), root, "archive/Nile.md", source, 0o644); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("create returned %v, want fs.ErrNotExist", err)
	}
}

func TestCreateReportsThePublishAndCleanupErrors(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	errPublish := errors.New("publish failed")
	calls := publishCalls{
		rename: func(string, string) error {
			if err := root.Close(); err != nil {
				t.Fatal(err)
			}
			return errPublish
		},
		link: refuseCall,
	}
	err := create(root, "Nile.md", strings.NewReader("source"), 0o644, calls, (*os.File).Sync)
	if !errors.Is(err, errPublish) || !errors.Is(err, os.ErrClosed) {
		t.Errorf("create returned %v, want both the publish and the cleanup errors", err)
	}
}

func TestCreateReportsTheDirectorySyncErrorAfterPublishing(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows does not sync the directory")
	}
	dir := t.TempDir()
	root := openTestRoot(t, dir)
	errDisk := errors.New("directory sync failed")
	sync := func(file *os.File) error {
		info, err := file.Stat()
		if err != nil {
			return err
		}
		if info.IsDir() {
			return errDisk
		}
		return nil
	}
	err := create(root, "Nile.md", strings.NewReader("source"), 0o644, getPublishWays(root)["link"], sync)
	if !errors.Is(err, errDisk) {
		t.Errorf("create returned %v, want the directory sync error", err)
	}
	checkFolder(t, dir, map[string]string{"Nile.md": "source"})
}

func TestCreateFallsBackWhenTheFilesystemRefusesRenameOrLink(t *testing.T) {
	for _, cause := range []error{syscall.EINVAL, syscall.EPERM, syscall.EACCES} {
		dir := t.TempDir()
		root := openTestRoot(t, dir)
		refuse := func(string, string) error { return cause }
		calls := publishCalls{rename: refuse, link: refuse}
		if err := create(root, "Nile.md", strings.NewReader("source"), 0o644, calls, (*os.File).Sync); err != nil {
			t.Fatalf("create after %v returned %v", cause, err)
		}
		checkFolder(t, dir, map[string]string{"Nile.md": "source"})
	}
}

func TestPublishReportsAMissingSourceOrParent(t *testing.T) {
	root := openTestRoot(t, t.TempDir())
	if err := copyToNewFile(root, "missing.md", "Nile.md", 0o644, (*os.File).Sync); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("copy returned %v, want fs.ErrNotExist", err)
	}
	if err := renameWithoutReplacing(root, "Nile.md", "archive/Nile.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("rename returned %v, want fs.ErrNotExist", err)
	}
}

func TestFillFileReportsTheCloseError(t *testing.T) {
	file, err := os.Create(filepath.Join(t.TempDir(), "Nile.md"))
	if err != nil {
		t.Fatal(err)
	}
	err = fillFile(file, strings.NewReader("source"), (*os.File).Close)
	if !errors.Is(err, fs.ErrClosed) {
		t.Errorf("fill returned %v, want fs.ErrClosed", err)
	}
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
