package vaultreader_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaulttest"
)

func openFolders(t *testing.T) (string, *vaultreader.Folders) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	reader, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	folders, err := vaultreader.ReadShape(reader)
	if err != nil {
		t.Fatal(err)
	}
	return root, folders
}

func TestAFolderThatArrivesIsReturnedToBeWalked(t *testing.T) {
	root, folders := openFolders(t)
	vaulttest.PlaceFile(t, root, "library/Delta.md")
	vaulttest.PlaceFile(t, root, "library/Heron.md")
	vaulttest.PlaceFile(t, root, "library/Reed.md")
	pos := filepath.Join(root, "library")

	paths, whole, walk := folders.GetConcernedPaths(pos)
	if whole {
		t.Fatal("a folder that arrived was answered as the whole vault")
	}
	if len(paths) != 0 {
		t.Errorf("the folder was walked where the events are drained: %v", paths)
	}
	if walk != pos {
		t.Fatalf("the folder was not passed to be walked: %q", walk)
	}

	target, whole := folders.GetPathsUnder(t.Context(), walk)
	if whole {
		t.Fatal("a folder of three notes was answered as the whole vault")
	}
	if len(target) != 3 {
		t.Errorf("the walk of the folder found %v", target)
	}
}

func TestACanceledWalkOfAFolderStops(t *testing.T) {
	root, folders := openFolders(t)
	vaulttest.PlaceFile(t, root, "library/Delta.md")
	vaulttest.PlaceFile(t, root, "library/Heron.md")
	vaulttest.PlaceFile(t, root, "library/Reed.md")
	pos := filepath.Join(root, "library")

	ctx, stop := context.WithCancel(t.Context())
	stop()
	if target, whole := folders.GetPathsUnder(ctx, pos); whole || len(target) != 0 {
		t.Errorf("a walk under a context that is done found %v (whole %v)", target, whole)
	}
}

// The shape does not distinguish a removed folder from a removed file, so a subtree the walk could
// not enter is a case the watch cannot resolve: the folder would later be removed and read as a file,
// and the index would keep returning the notes it contained.
func TestAFolderTheWalkCouldNotEnterIsTheWholeVault(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows folders have no permission bits to remove")
	}
	if os.Geteuid() == 0 {
		t.Skip("root enters every folder")
	}
	root, folders := openFolders(t)

	// The folder arrives whole, with one subfolder nothing may enter.
	vaulttest.PlaceFile(t, root, "library/Delta.md")
	pos := filepath.Join(root, "library")
	shutPath := filepath.Join(pos, "shut")
	if err := os.MkdirAll(filepath.Join(shutPath, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shutPath, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(shutPath, 0o755); err != nil {
			t.Error(err)
		}
	})

	if _, whole := folders.GetPathsUnder(t.Context(), pos); !whole {
		t.Fatal("a folder the walk could not enter was not answered as the whole vault")
	}
	if folders.IsKnownFolder("library/shut/deep") {
		t.Error("a folder behind one that could not be entered is in the shape")
	}
}

func TestReadShapeReportsAFolderItCouldNotEnter(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows folders have no permission bits to remove")
	}
	if os.Geteuid() == 0 {
		t.Skip("root enters every folder")
	}
	root := t.TempDir()
	shutPath := filepath.Join(root, "shut")
	if err := os.MkdirAll(filepath.Join(shutPath, "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shutPath, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(shutPath, 0o755); err != nil {
			t.Error(err)
		}
	})

	reader, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	shape, why := vaultreader.ReadShape(reader)
	if why == nil {
		t.Fatal("a folder the walk could not enter was not reported")
	}
	if shape.Indexed["shut/deep"] {
		t.Error("a folder behind one that could not be entered is in the shape")
	}
}
