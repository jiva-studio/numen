package atomicfile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A file is renamed over while another program has it open. Windows rejects a
// rename over a file opened without a delete share, and programs that do this
// (the search indexer, a backup reader, a virus scanner) release the file
// within moments.
func TestRenameRetriesWhileAHandleIsHeld(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")
	if err := os.WriteFile(target, []byte("the old content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	siblingPath := filepath.Join(dir, ".state.json.new")
	if err := os.WriteFile(siblingPath, []byte("the new content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Both ends of the move are the root's own names, so neither can be carried
	// out of it by a link put in the way.
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	handle := openHandle(t, target)
	// The other program lets the file go once the first rename has been refused.
	var refused, closeErr error
	isClosed := false
	rename := func() error {
		err := root.Rename(".state.json.new", "state.json")
		if !isClosed {
			refused, closeErr, isClosed = err, syscall.CloseHandle(handle), true
		}
		return err
	}

	if err := retryRename(getContextWait(t.Context()), rename, isFileInUse, getWaits()); err != nil {
		t.Fatalf("the rename failed while the file was held: %v", errors.Join(err, closeErr))
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	if !isFileInUse(refused) {
		t.Errorf("the first rename ended with %v, want it refused while the file was held", refused)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "the new content\n" {
		t.Errorf("the file holds %q", got)
	}
}

func openHandle(t *testing.T, path string) syscall.Handle {
	t.Helper()

	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	handle, err := syscall.CreateFile(
		name,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL,
		0,
	)
	if err != nil {
		t.Fatal(err)
	}
	return handle
}

// A file that is never released fails, and the save reports the failure.
func TestRenameOverAHandleNothingReleasesIsRefused(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "state.json")
	if err := os.WriteFile(target, []byte("the old content\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	siblingPath := filepath.Join(dir, ".state.json.new")
	if err := os.WriteFile(siblingPath, []byte("the new content\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(); err != nil {
			t.Error(err)
		}
	})

	handle := openHandle(t, target)
	t.Cleanup(func() {
		if err := syscall.CloseHandle(handle); err != nil {
			t.Error(err)
		}
	})

	if err := Rename(t.Context(), root, ".state.json.new", "state.json"); err == nil {
		t.Error("the rename was reported as landed over a file nothing let go of")
	}
}
