package vaultfolder_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func writeFile(t *testing.T, path string, modified time.Time) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
}

func TestTheStateOfAPathTellsAbsentFileEmptyAndFilledFolder(t *testing.T) {
	clock := testsupport.NewClock()
	root := t.TempDir()
	filled := filepath.Join(root, "filled")
	if err := os.Mkdir(filled, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(filled, "a.md"), clock.Now())
	file := filepath.Join(root, "file.md")
	writeFile(t, file, clock.Now())
	var folders vaultfolder.Folders

	absent, absentErr := folders.GetFolderState(filepath.Join(root, "none"))
	asFile, fileErr := folders.GetFolderState(file)
	top, topErr := folders.GetFolderState(root + string(os.PathSeparator) + ".")
	asFilled, filledErr := folders.GetFolderState(filled)

	for _, err := range []error{absentErr, fileErr, topErr, filledErr} {
		if err != nil {
			t.Fatal(err)
		}
	}
	if absent.Exists {
		t.Errorf("an absent path exists: %+v", absent)
	}
	if !asFile.Exists || asFile.IsFolder {
		t.Errorf("a file is %+v", asFile)
	}
	if !top.Exists || !top.IsFolder || top.IsEmpty {
		t.Errorf("a folder holding two entries is %+v", top)
	}
	if !asFilled.IsFolder || asFilled.IsEmpty {
		t.Errorf("a filled folder is %+v", asFilled)
	}
}

func TestAFolderIsMadeEmpty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "Notes")
	var folders vaultfolder.Folders

	if err := folders.CreateFolder(path); err != nil {
		t.Fatal(err)
	}

	state, err := folders.GetFolderState(path)
	if err != nil {
		t.Fatal(err)
	}
	if !state.IsFolder || !state.IsEmpty {
		t.Errorf("the made folder is %+v", state)
	}
}

func TestOnlyWhatWasMadeSinceTheCallIsRemoved(t *testing.T) {
	clock := testsupport.NewClock()
	path := t.TempDir()
	since := clock.Now()
	service := filepath.Join(path, ".numen")
	if err := os.Mkdir(service, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(service, "vault.json"), since)
	var folders vaultfolder.Folders

	if err := folders.RemoveCreated(path, since); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("%d entries made by the call are left", len(entries))
	}
}

func TestRemoveCreated_FileOlderThanSince_KeepsAllEntries(t *testing.T) {
	clock := testsupport.NewClock()
	path := t.TempDir()
	since := clock.Now()
	writeFile(t, filepath.Join(path, "mine.md"), since.Add(-time.Hour))
	writeFile(t, filepath.Join(path, "ours.md"), since)
	var folders vaultfolder.Folders

	if err := folders.RemoveCreated(path, since); err != nil {
		t.Fatal(err)
	}

	entries, err := os.ReadDir(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 {
		t.Errorf("%d entries are left, want both", len(entries))
	}
}

func TestAFolderIsRemovedOnlyWhenItIsEmpty(t *testing.T) {
	clock := testsupport.NewClock()
	root := t.TempDir()
	empty := filepath.Join(root, "empty")
	filled := filepath.Join(root, "filled")
	for _, path := range []string{empty, filled} {
		if err := os.Mkdir(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(filled, "a.md"), clock.Now())
	var folders vaultfolder.Folders

	if err := folders.RemoveEmptyFolder(empty); err != nil {
		t.Fatal(err)
	}
	if err := folders.RemoveEmptyFolder(filled); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(empty); !os.IsNotExist(err) {
		t.Errorf("the empty folder was kept: %v", err)
	}
	if _, err := os.Stat(filled); err != nil {
		t.Errorf("the filled folder was removed: %v", err)
	}
}

func TestTheRealPathResolvesLinksAndKeepsThePartThatDoesNotExistYet(t *testing.T) {
	root := testsupport.CreateTempDir(t)
	shelf := filepath.Join(root, "Shelf")
	if err := os.Mkdir(shelf, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "Alias")
	if err := os.Symlink(shelf, link); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}
	var folders vaultfolder.Folders

	cases := map[string]string{
		link:                                    shelf,
		filepath.Join(link, "Travel"):           filepath.Join(shelf, "Travel"),
		filepath.Join(link, "Travel", "Spring"): filepath.Join(shelf, "Travel", "Spring"),
		filepath.Join("Missing", "Travel"):      filepath.Join("Missing", "Travel"),
	}

	for path, want := range cases {
		if got := folders.GetRealPath(path); got != want {
			t.Errorf("the real path of %s is %s, want %s", path, got, want)
		}
	}
}

func TestDeleteFolderTakesTheFolderWithWhatItHoldsAndLeavesItsNeighbour(t *testing.T) {
	clock := testsupport.NewClock()
	root := t.TempDir()
	vault, neighbour := filepath.Join(root, "Garden"), filepath.Join(root, "Kitchen")
	for _, folder := range []string{filepath.Join(vault, "Beds"), neighbour} {
		if err := os.MkdirAll(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeFile(t, filepath.Join(vault, "Beds", "Tomatoes.md"), clock.Now())
	writeFile(t, filepath.Join(neighbour, "Soup.md"), clock.Now())
	var folders vaultfolder.Folders

	err := folders.DeleteFolder(vault)
	againErr := folders.DeleteFolder(vault)

	if err != nil || againErr != nil {
		t.Fatalf("DeleteFolder = %v, then %v", err, againErr)
	}
	if _, err := os.Stat(vault); !os.IsNotExist(err) {
		t.Errorf("the folder is still there: %v", err)
	}
	if _, err := os.Stat(filepath.Join(neighbour, "Soup.md")); err != nil {
		t.Errorf("the neighbour lost its note: %v", err)
	}
}
