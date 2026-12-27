package file_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultwriter"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/file"
)

func TestAFolderIsMadeWithTheFoldersAboveIt(t *testing.T) {
	v := vaulttest.NewVault(t, nil)

	create := file.NewCreateFolder(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil)
	// A folder that is already there is no error.
	for range 2 {
		if err := create.Execute(t.Context(), v, "a/b/c"); err != nil {
			t.Fatal(err)
		}
	}
	if info, err := os.Stat(filepath.Join(v.Path, "a", "b", "c")); err != nil || !info.IsDir() {
		t.Fatalf("the folder was not made: %v", err)
	}
}

func TestCreateFolder_RejectsThePathOfAFile(t *testing.T) {
	v := vaulttest.NewVault(t, map[string]string{"Entropy.md": "# Entropy\n"})

	err := file.NewCreateFolder(vaultwriter.VaultWriters{Locks: vaultwriter.NewLocks()}, nil).Execute(t.Context(), v, "Entropy.md")

	if !errors.Is(err, vault.ErrAlreadyExists) {
		t.Errorf("got %v, want ErrAlreadyExists", err)
	}
	if raw, err := os.ReadFile(filepath.Join(v.Path, "Entropy.md")); err != nil || string(raw) != "# Entropy\n" {
		t.Errorf("the file holds %q, %v", raw, err)
	}
}
