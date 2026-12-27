package vaultwriter

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
)

func TestATargetOutsideTheRootHasNoRelativeName(t *testing.T) {
	root := t.TempDir()
	for _, target := range []string{filepath.Dir(root), filepath.Join(filepath.Dir(root), "other.md")} {
		if _, err := getRelativeName(root, target); !errors.Is(err, vault.ErrOutside) {
			t.Errorf("the name of %s returned %v, want ErrOutside", target, err)
		}
	}
}

func TestOnlyTheServiceFolderAndTheTrashAreOurs(t *testing.T) {
	writer, err := OpenForWriting(t.TempDir(), vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{
		".numen/state.json": true, ".trash/old.md": true, ".TRASH/sub/old.md": true, "notes/a.md": false,
	} {
		if got := writer.isOurs(path); got != want {
			t.Errorf("isOurs(%q) = %v, want %v", path, got, want)
		}
	}
}
