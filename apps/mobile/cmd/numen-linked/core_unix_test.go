//go:build unix

package main

import (
	"bytes"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestStartCoreMakesTheVaultFolderReadableByEveryone(t *testing.T) {
	previous := syscall.Umask(0)
	t.Cleanup(func() { syscall.Umask(previous) })
	dir := t.TempDir()
	for _, name := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME"} {
		t.Setenv(name, dir)
	}
	var errOut bytes.Buffer
	core, err := startCore(dir, &errOut)
	if err != nil {
		t.Fatalf("startCore: %v\n%s", err, errOut.String())
	}
	t.Cleanup(func() {
		if err := core.Close(); err != nil {
			t.Error(err)
		}
	})
	info, err := os.Stat(filepath.Join(dir, "vault"))
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o755 {
		t.Errorf("the vault folder is %v, want 0755", got)
	}
}
