package tempfiles

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

func TestFilesWriteReadCopyJoinAndTempDir(t *testing.T) {
	var f Files

	path, err := f.WriteTemp("numen-test-*.txt", []byte("hello world"))
	if err != nil {
		t.Fatalf("WriteTemp: %v", err)
	}
	t.Cleanup(func() {
		if rmErr := os.Remove(path); rmErr != nil && !errors.Is(rmErr, os.ErrNotExist) {
			t.Errorf("remove temp file: %v", rmErr)
		}
	})

	got, err := f.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != "hello world" {
		t.Errorf("ReadFile = %q, want %q", got, "hello world")
	}

	var buf bytes.Buffer
	if err := f.CopyFile(path, &buf); err != nil {
		t.Fatalf("CopyFile: %v", err)
	}
	if buf.String() != "hello world" {
		t.Errorf("CopyFile wrote %q, want %q", buf.String(), "hello world")
	}

	writeErr := errors.New("write failed")
	if err := f.CopyFile(path, failingWriter{err: writeErr}); !errors.Is(err, writeErr) {
		t.Errorf("CopyFile(failingWriter) = %v, want %v", err, writeErr)
	}

	var createdDir string
	if err := f.WithTempDir("numen-dir-*", func(dir string) error {
		createdDir = dir
		target := f.Join(dir, "a.txt")
		if target != filepath.Join(dir, "a.txt") {
			t.Errorf("Join = %q, want %q", target, filepath.Join(dir, "a.txt"))
		}
		if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
			return err
		}
		names, err := f.ReadDir(dir)
		if err != nil {
			return err
		}
		if !slices.Equal(names, []string{"a.txt"}) {
			t.Errorf("ReadDir = %v, want [a.txt]", names)
		}
		return nil
	}); err != nil {
		t.Fatalf("WithTempDir: %v", err)
	}
	if _, err := os.Stat(createdDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("temp dir %q still exists after WithTempDir: %v", createdDir, err)
	}
}

func TestFilesErrors(t *testing.T) {
	var f Files

	if _, err := f.WriteTemp("bad/pattern", []byte("x")); err == nil {
		t.Error("WriteTemp(bad pattern) returned nil error")
	}
	if _, err := f.ReadDir(filepath.Join(t.TempDir(), "missing")); err == nil {
		t.Error("ReadDir(missing) returned nil error")
	}
	if err := f.CopyFile(filepath.Join(t.TempDir(), "missing"), &bytes.Buffer{}); err == nil {
		t.Error("CopyFile(missing) returned nil error")
	}
	if err := f.WithTempDir("bad/pattern", func(string) error { return nil }); err == nil {
		t.Error("WithTempDir(bad pattern) returned nil error")
	}
	cbErr := errors.New("callback failed")
	if err := f.WithTempDir("numen-dir-*", func(string) error { return cbErr }); !errors.Is(err, cbErr) {
		t.Errorf("WithTempDir(cbErr) = %v, want %v", err, cbErr)
	}
}

func TestDeleteRemovesTheFileAndTakesAMissingOneAsDeleted(t *testing.T) {
	var f Files
	name := filepath.Join(t.TempDir(), "numen-info-mill.json")
	if err := os.WriteFile(name, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := f.Delete(name); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := os.Stat(name); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the file is still there after Delete (%v)", err)
	}
	if err := f.Delete(name); err != nil {
		t.Errorf("Delete of a file that is not there = %v, want nil", err)
	}
}

func TestGetFolderSizeCountsTheFilesOfTheFolderAndItsFolders(t *testing.T) {
	var f Files
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "copy.f137.mp4.part"), make([]byte, 300), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "fragments"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fragments", "frag1"), make([]byte, 200), 0o600); err != nil {
		t.Fatal(err)
	}

	if size, err := f.GetFolderSize(dir); size != 500 || err != nil {
		t.Errorf("GetFolderSize = %d, %v, want 500, nil", size, err)
	}
	if _, err := f.GetFolderSize(filepath.Join(dir, "missing")); err != nil {
		t.Errorf("GetFolderSize of a folder that is not there = %v, want nil", err)
	}
}
