//go:build unix

package tempfiles

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

func TestAFailedWriteRemovesTheIncompleteFile(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatal(err)
	}
	// The file size limit and signal disposition apply to the whole process.
	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
			t.Error(err)
		}
		signal.Reset(syscall.SIGXFSZ)
	})
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 1, Max: before.Max}); err != nil {
		t.Fatal(err)
	}
	path, err := (Files{}).WriteTemp("media-*", []byte("two bytes or more"))
	if path != "" || !errors.Is(err, syscall.EFBIG) {
		t.Errorf("WriteTemp = %q, %v, want the write error and no path", path, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the failed write left %v", entries)
	}
}

func TestReadDirReportsAnEntryItCannotInspect(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not hold for root")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "captions"), []byte("text"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o400); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	entries, err := (Files{}).ReadDir(dir)
	if entries != nil || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("ReadDir = %v, %v, want the permission error and no entries", entries, err)
	}
}

func TestReadDirSkipsTheDirectoryDescriptorClosedDuringTheRead(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the descriptor directory is a Linux procfs feature")
	}
	const dir = "/proc/self/fd"
	open := func() *os.File {
		t.Helper()
		file, err := os.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := file.Close(); err != nil && !errors.Is(err, fs.ErrClosed) {
				t.Error(err)
			}
		})
		return file
	}
	// The directory read takes the available descriptor and closes it before Info. Keep a later name open.
	gap, next := open(), open()
	for fmt.Sprint(gap.Fd()) >= fmt.Sprint(next.Fd()) {
		gap, next = next, open()
	}
	want := fmt.Sprint(next.Fd())
	if err := gap.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := (Files{}).ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(entries, func(entry download.FileEntry) bool { return entry.Name == want }) {
		t.Errorf("the listing stopped before descriptor %s", want)
	}
}

func TestWithTempDirReportsBothTheWorkAndCleanupFailures(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("file permissions do not hold for root")
	}
	t.Setenv("TMPDIR", t.TempDir())
	failure := errors.New("the download stopped")
	err := (Files{}).WithTempDir("media-*", func(dir string) error {
		if err := os.WriteFile(filepath.Join(dir, "part"), []byte("text"), 0o600); err != nil {
			return err
		}
		if err := os.Chmod(dir, 0o500); err != nil {
			return err
		}
		t.Cleanup(func() {
			if err := os.Chmod(dir, 0o700); err != nil {
				t.Error(err)
			}
		})
		return failure
	})
	if !errors.Is(err, failure) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("WithTempDir = %v, want the download and cleanup errors", err)
	}
}
