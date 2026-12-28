package container_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/indexfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestOpenIndex_RejectsConfigWithoutIndexPath(t *testing.T) {
	t.Parallel()
	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{RegistryPath: filepath.Join(t.TempDir(), "vaults.json")},
	}, nil)
	if _, err := container.OpenIndex(cfg.Config, cfg.Resources, t.Context()); !errors.Is(err, indexfolder.ErrNoPath) {
		t.Fatalf("OpenIndex without IndexPath: %v, want ErrNoIndexPath", err)
	}
	if _, err := cfg.OpenWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), container.WindowRequest{Out: io.Discard}); !errors.Is(err, indexfolder.ErrNoPath) {
		t.Fatalf("OpenWindow without IndexPath: %v, want ErrNoIndexPath", err)
	}
}

func TestOpenIndexOpensTheNamedDatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "data", "index.db")
	db, err := container.OpenIndex(container.Config{
		Paths: container.Paths{IndexPath: path},
	}, container.NewResources(), t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, db)
	if db.File != path {
		t.Errorf("opened %q, want %q", db.File, path)
	}
}

// An index path below a plain file has no folder to be kept in.
func TestAnIndexPathBelowAFileCannotBeOpened(t *testing.T) {
	isolate(t)
	dir := t.TempDir()
	file := filepath.Join(dir, "plain")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	db, err := container.OpenIndex(container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(file, "index.db")},
	}, container.NewResources(), t.Context())
	if err == nil {
		testsupport.Close(t, db)
		t.Fatal("an index was opened below a file")
	}
	if db != nil {
		t.Error("an index came back with the error")
	}
}

// A folder is not an index, and opening one returns an error.
func TestAFolderCannotBeOpenedAsAnIndex(t *testing.T) {
	isolate(t)
	db, err := container.OpenIndex(container.Config{
		Paths: container.Paths{IndexPath: t.TempDir()},
	}, container.NewResources(), t.Context())
	if err == nil {
		testsupport.Close(t, db)
		t.Fatal("a folder was opened as an index")
	}
	if db != nil {
		t.Error("an index came back with the error")
	}
}

func TestWatchingAnIndexWithNoFolderReturnsSo(t *testing.T) {
	isolate(t)
	file := filepath.Join(t.TempDir(), "plain")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	moves, err := container.Moves(container.NewTestInstallation(container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(file, "index.db")},
	}, nil), t.Context())
	if err == nil {
		t.Error("an index below a file was watched")
	}
	if moves != nil {
		t.Error("a channel came back with the error")
	}
}
