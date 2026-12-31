package tempfiles

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

type failingWriter struct{ err error }

func (w failingWriter) Write([]byte) (int, error) { return 0, w.err }

type closingWriter struct{ io.Writer }

func (w closingWriter) ReadFrom(src io.Reader) (int64, error) {
	closer, ok := src.(io.Closer)
	if !ok {
		return 0, errors.New("the source has no Close method")
	}
	n, err := io.Copy(w.Writer, src)
	return n, errors.Join(err, closer.Close())
}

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
	if err := f.CopyFile(path, closingWriter{Writer: io.Discard}); !errors.Is(err, os.ErrClosed) {
		t.Errorf("CopyFile(closingWriter) = %v, want the error of closing the file twice", err)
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
		entries, err := f.ReadDir(dir)
		if err != nil {
			return err
		}
		if want := []download.FileEntry{{Name: "a.txt", Size: 1}}; !slices.Equal(entries, want) {
			t.Errorf("ReadDir = %v, want %v", entries, want)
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
	} else if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("CopyFile(missing) = %v, want os.ErrNotExist", err)
	}
	if err := f.WithTempDir("bad/pattern", func(string) error { return nil }); err == nil {
		t.Error("WithTempDir(bad pattern) returned nil error")
	}
	cbErr := errors.New("callback failed")
	if err := f.WithTempDir("numen-dir-*", func(string) error { return cbErr }); !errors.Is(err, cbErr) {
		t.Errorf("WithTempDir(cbErr) = %v, want %v", err, cbErr)
	}
}

func TestDeleteRemovesTheFileAndIgnoresAMissingFile(t *testing.T) {
	var f Files
	dir := t.TempDir()
	name := filepath.Join(dir, "numen-info-mill.json")
	if err := os.WriteFile(name, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := f.Delete(dir); err == nil {
		t.Error("Delete accepted a nonempty directory")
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
