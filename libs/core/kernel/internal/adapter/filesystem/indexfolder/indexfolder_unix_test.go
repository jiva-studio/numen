//go:build unix

package indexfolder_test

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/indexfolder"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
)

func TestPrepareCreatesAFolderWithThePermissionsOfTheUmask(t *testing.T) {
	umask := syscall.Umask(0)
	syscall.Umask(umask)
	path := filepath.Join(t.TempDir(), "state", "index.db")

	if _, err := indexfolder.Prepare(path); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if want := os.FileMode(0o755) &^ os.FileMode(checkedint.ClampUint32(umask)); info.Mode().Perm() != want {
		t.Errorf("the folder of the index is %v, want %v", info.Mode().Perm(), want)
	}
}
