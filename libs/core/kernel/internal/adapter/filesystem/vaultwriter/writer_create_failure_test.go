//go:build unix

package vaultwriter

import (
	"errors"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
)

const maxFileBytes = 1 << 20

// limitFileSize makes a write past the limit fail as a write to a full disk does. The limit is of the whole process, so
// the test that sets it is not parallel.
func limitFileSize(t *testing.T) {
	t.Helper()
	var was syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
		t.Fatal(err)
	}
	signal.Ignore(syscall.SIGXFSZ)
	t.Cleanup(func() {
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &was); err != nil {
			t.Error(err)
		}
		signal.Reset(syscall.SIGXFSZ)
	})
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: maxFileBytes, Max: was.Max}); err != nil {
		t.Fatal(err)
	}
}

func TestCreate_LeavesNoFileWhenTheContentCannotBeWritten(t *testing.T) {
	dir := t.TempDir()
	w, err := OpenForWriting(dir, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	limitFileSize(t)

	err = w.Create(t.Context(), "Shopping list.md", []byte(strings.Repeat("milk ", maxFileBytes)))

	if !errors.Is(err, syscall.EFBIG) {
		t.Errorf("error = %v, want the error of the write", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "Shopping list.md")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failed creation left a file: %v", err)
	}
}
