//go:build unix

package atomicfile_test

import (
	"errors"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/atomicfile"
)

func TestRemoveEmptyFolderRejectsAPipeAsTheParent(t *testing.T) {
	dir := t.TempDir()
	root := openRoot(t, dir)
	if err := syscall.Mkfifo(filepath.Join(dir, "archive"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.RemoveEmptyFolder(root, "archive/2026"); !errors.Is(err, syscall.ENOTDIR) {
		t.Errorf("remove returned %v, want ENOTDIR", err)
	}
}
