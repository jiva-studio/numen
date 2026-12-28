//go:build unix

package atomicfile

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestEveryWayToPublishAppliesTheUmaskToTheMode(t *testing.T) {
	// The umask is of the whole process, so the test that sets it is not parallel.
	umask := syscall.Umask(0o027)
	t.Cleanup(func() { syscall.Umask(umask) })
	for _, way := range []string{"rename", "link", "copy"} {
		dir := t.TempDir()
		root := openTestRoot(t, dir)
		if err := create(root, "Ganges.md", strings.NewReader("source"), 0o644, getPublishWays(root)[way], (*os.File).Sync); err != nil {
			t.Fatalf("%s: %v", way, err)
		}
		info, err := os.Stat(filepath.Join(dir, "Ganges.md"))
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Errorf("%s: the mode is %v, want 0640", way, info.Mode().Perm())
		}
	}
}
