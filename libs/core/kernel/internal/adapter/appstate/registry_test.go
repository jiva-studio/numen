package appstate_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newRegistry(t *testing.T) *appstate.VaultRegistry {
	t.Helper()
	return appstate.OpenAt(filepath.Join(t.TempDir(), "state", "vaults.json"))
}

func TestMissingFileIsAnEmptyList(t *testing.T) {
	// A first run has no registry yet, and that is not an error.
	got, err := newRegistry(t).List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Errorf("got %v", got)
	}
}

func TestSaveThenAll(t *testing.T) {
	r := newRegistry(t)
	v := domain.Vault{ID: "01AAA", Name: "personal", Path: "/home/user/notes"}
	if err := r.Save(v); err != nil {
		t.Fatal(err)
	}
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != v {
		t.Errorf("got %v", got)
	}
}

func TestSavingTheSameIdentityMovesTheVault(t *testing.T) {
	r := newRegistry(t)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/old"}); err != nil {
		t.Fatal(err)
	}
	// The identity moves with the folder; the registry records only where it was
	// last seen, so re-adding moves the entry and does not duplicate it.
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/new"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d entries, want 1", len(got))
	}
	if got[0].Path != "/new" {
		t.Errorf("path = %s, want /new", got[0].Path)
	}
}

func TestFindAcceptsNamePathAndIdentity(t *testing.T) {
	r := newRegistry(t)
	dir := t.TempDir()
	v := domain.Vault{ID: "01AAA", Name: "Personal", Path: dir}
	if err := r.Save(v); err != nil {
		t.Fatal(err)
	}

	for _, input := range []string{"01AAA", "Personal", "personal", dir} {
		got, found, err := r.FindVault(input)
		if err != nil {
			t.Fatal(err)
		}
		if !found {
			t.Errorf("%q found nothing", input)
			continue
		}
		if got.ID != v.ID {
			t.Errorf("%q found %s", input, got.ID)
		}
	}

	if _, found, err := r.FindVault("nothing like this"); err != nil || found {
		t.Errorf("unknown name matched: %v %v", found, err)
	}
}

// TestNothingNamesNoVault. A path is resolved against the folder this process
// was started in, and a vault standing there is still not what nothing names.
func TestNothingNamesNoVault(t *testing.T) {
	here, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	r := newRegistry(t)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: here}); err != nil {
		t.Fatal(err)
	}

	got, found, err := r.FindVault("")
	if err != nil {
		t.Fatal(err)
	}
	if found {
		t.Errorf("nothing named the vault %s at %s", got.Name, got.Path)
	}
}

func TestRemoveConsumesAVaultOffTheList(t *testing.T) {
	r := newRegistry(t)
	vault := domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}
	if err := r.Save(vault); err != nil {
		t.Fatal(err)
	}
	if err := r.Save(domain.Vault{ID: "01BBB", Name: "work", Path: "/work"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("01BBB"); err != nil {
		t.Fatal(err)
	}
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != vault {
		t.Errorf("got %v, want only %v", got, vault)
	}
}

func TestRemovingAVaultThatIsNotOnTheListIsNotAnError(t *testing.T) {
	r := newRegistry(t)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("01NEVERADDED"); err != nil {
		t.Errorf("removing what is not there: %v", err)
	}
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Errorf("got %v, want the list untouched", got)
	}
}

func TestTheVaultOpenedLastSurvivesARoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vaults.json")
	v := domain.Vault{ID: "01BBB", Name: "work", Path: "/work"}
	first := appstate.OpenAt(path)
	if err := first.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}
	if err := first.Save(v); err != nil {
		t.Fatal(err)
	}
	if err := first.RecordOpened(v.ID); err != nil {
		t.Fatal(err)
	}

	// A second registry over the same file is the next run of the application.
	got, found, err := appstate.OpenAt(path).GetLastVault()
	if err != nil {
		t.Fatal(err)
	}
	if !found || got != v {
		t.Errorf("last = %v %v, want %v", got, found, v)
	}
}

func TestNothingWasOpenedUntilAVaultIs(t *testing.T) {
	r := newRegistry(t)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}
	if got, found, err := r.GetLastVault(); err != nil || found {
		t.Errorf("last = %v %v %v, want nothing", got, found, err)
	}
}

func TestRemovingTheVaultOpenedLastForgetsThatItWas(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vaults.json")
	r := appstate.OpenAt(path)
	for _, v := range []domain.Vault{
		{ID: "01AAA", Name: "personal", Path: "/notes"},
		{ID: "01BBB", Name: "work", Path: "/work"},
	} {
		if err := r.Save(v); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.RecordOpened("01BBB"); err != nil {
		t.Fatal(err)
	}
	if err := r.Remove("01BBB"); err != nil {
		t.Fatal(err)
	}

	if got, found, err := r.GetLastVault(); err != nil || found {
		t.Errorf("last = %v %v %v, want nothing", got, found, err)
	}
	// The file does not contain it either: an identity that no list entry
	// carries is absent from the file.
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "01BBB") {
		t.Errorf("the removed vault is still named in the file: %s", raw)
	}
}

func TestOpeningAVaultThatIsNotOnTheListIsRefused(t *testing.T) {
	r := newRegistry(t)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}
	if err := r.RecordOpened("01NEVERADDED"); err == nil {
		t.Fatal("an identity nothing on the list carries was recorded")
	}
	if got, found, err := r.GetLastVault(); err != nil || found {
		t.Errorf("last = %v %v %v, want nothing", got, found, err)
	}
}

func TestFileIsReadableByAHuman(t *testing.T) {
	// The registry is JSON, so it can be opened and edited when the application
	// does not start; its shape is part of the contract.
	path := filepath.Join(t.TempDir(), "vaults.json")
	r := appstate.OpenAt(path)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		V      int                 `json:"v"`
		Vaults []map[string]string `json:"vaults"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	if parsed.V != 1 || len(parsed.Vaults) != 1 ||
		parsed.Vaults[0]["id"] != "01AAA" ||
		parsed.Vaults[0]["name"] != "personal" ||
		parsed.Vaults[0]["path"] != "/notes" {
		t.Errorf("unexpected shape: %s", raw)
	}
}

func TestTheFileNamesTheVaultOpenedLast(t *testing.T) {
	// Part of the same contract: the file shows which vault the application opens,
	// and the key is absent until one has been opened.
	path := filepath.Join(t.TempDir(), "vaults.json")
	r := appstate.OpenAt(path)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}

	shape := func() map[string]any {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var parsed map[string]any
		if err := json.Unmarshal(raw, &parsed); err != nil {
			t.Fatalf("not valid JSON: %v", err)
		}
		return parsed
	}

	if _, present := shape()["last"]; present {
		t.Errorf("nothing has been opened, and the file says one was: %v", shape())
	}
	if err := r.RecordOpened("01AAA"); err != nil {
		t.Fatal(err)
	}
	if got := shape()["last"]; got != "01AAA" {
		t.Errorf("last = %v, want 01AAA", got)
	}
}

func readVaultPathsInFile(t *testing.T, file string) map[string]string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var parsed struct {
		Vaults []struct {
			ID   string `json:"id"`
			Path string `json:"path"`
		} `json:"vaults"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("not valid JSON: %v", err)
	}
	paths := make(map[string]string, len(parsed.Vaults))
	for _, v := range parsed.Vaults {
		paths[v.ID] = v.Path
	}
	return paths
}

// makeResolvedFolder makes a folder whose path has no links in it, as the path of an added vault has none.
func makeResolvedFolder(t *testing.T) string {
	t.Helper()
	folder, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return folder
}

// movableList is a list of vaults in a folder that can be renamed.
type movableList struct {
	*appstate.VaultRegistry
	folder string
}

func newMovableList(t *testing.T) *movableList {
	t.Helper()
	folder := filepath.Join(makeResolvedFolder(t), "container-1")
	return &movableList{VaultRegistry: appstate.OpenAt(filepath.Join(folder, "vaults.json")), folder: folder}
}

func (l *movableList) move(t *testing.T) {
	t.Helper()
	moved := filepath.Join(filepath.Dir(l.folder), "container-2")
	if err := os.Rename(l.folder, moved); err != nil {
		t.Fatal(err)
	}
	l.VaultRegistry, l.folder = appstate.OpenAt(filepath.Join(moved, "vaults.json")), moved
}

func expectVaults(t *testing.T, r *appstate.VaultRegistry, want ...domain.Vault) {
	t.Helper()
	if got, err := r.List(); err != nil || !slices.Equal(got, want) {
		t.Errorf("list = %v %v, want %v", got, err, want)
	}
}

func TestAVaultInTheFolderOfTheListIsReadAtTheNewPathOfTheFolder(t *testing.T) {
	list := newMovableList(t)
	v := domain.Vault{ID: "01AAA", Name: "Garden", Path: filepath.Join(list.folder, "vaults", "Garden"), ManagedBy: "md.example.sync"}
	if err := list.Save(v); err != nil {
		t.Fatal(err)
	}
	if err := list.RecordOpened(v.ID); err != nil {
		t.Fatal(err)
	}

	list.move(t)

	v.Path = filepath.Join(list.folder, "vaults", "Garden")
	expectVaults(t, list.VaultRegistry, v)
	if got, found, err := list.GetLastVault(); err != nil || !found || got != v {
		t.Errorf("last = %v %v %v, want %v", got, found, err, v)
	}
	for _, input := range []string{"01AAA", "garden", v.Path} {
		if got, found, err := list.FindVault(input); err != nil || !found || got != v {
			t.Errorf("%q found %v %v %v, want %v", input, got, found, err, v)
		}
	}
}

func TestTheFileKeepsOnlyAVaultInItsFolderRelative(t *testing.T) {
	parent := makeResolvedFolder(t)
	folder := filepath.Join(parent, "numen")
	file := filepath.Join(folder, "vaults.json")
	for _, c := range []struct{ name, path, kept string }{
		{"a folder beside the list", filepath.Join(folder, "vault"), "vault"},
		{"a folder deeper in the folder of the list", filepath.Join(folder, "vaults", "Garden"), "vaults/Garden"},
		{"a folder elsewhere", filepath.Join(parent, "notes"), filepath.Join(parent, "notes")},
		{"a sibling whose name begins with the name of the folder", filepath.Join(parent, "numen-notes"), filepath.Join(parent, "numen-notes")},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := appstate.OpenAt(file)
			v := domain.Vault{ID: "01AAA", Name: "personal", Path: c.path}
			if err := r.Save(v); err != nil {
				t.Fatal(err)
			}

			if got := readVaultPathsInFile(t, file)["01AAA"]; got != c.kept {
				t.Errorf("the file keeps the path %q, want %q", got, c.kept)
			}
			expectVaults(t, r, v)
		})
	}
}

// The path of an added vault has its links resolved, and the path of the list may go through one: on iOS /var is a link
// to /private/var.
func TestAVaultInTheFolderOfAListReachedThroughALinkIsKeptRelative(t *testing.T) {
	parent := makeResolvedFolder(t)
	folder := filepath.Join(parent, "private", "numen")
	if err := os.MkdirAll(filepath.Join(folder, "vault"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(parent, "private"), filepath.Join(parent, "link")); err != nil {
		t.Skipf("no links here: %v", err)
	}
	file := filepath.Join(parent, "link", "numen", "vaults.json")
	r := appstate.OpenAt(file)
	v := domain.Vault{ID: "01AAA", Name: "personal", Path: filepath.Join(folder, "vault")}
	if err := r.Save(v); err != nil {
		t.Fatal(err)
	}

	if got := readVaultPathsInFile(t, file)["01AAA"]; got != "vault" {
		t.Errorf("the file keeps the path %q, want %q", got, "vault")
	}
	expectVaults(t, r, v)
}

func TestAVaultOutsideTheFolderOfTheListStaysWhereItIsWhenTheFolderMoves(t *testing.T) {
	list := newMovableList(t)
	outside := []domain.Vault{
		{ID: "01AAA", Name: "elsewhere", Path: filepath.Join(filepath.Dir(list.folder), "notes")},
		{ID: "01BBB", Name: "sibling", Path: list.folder + "-notes"},
	}
	for _, v := range outside {
		if err := list.Save(v); err != nil {
			t.Fatal(err)
		}
	}

	list.move(t)

	expectVaults(t, list.VaultRegistry, outside...)
}

func TestVaultsAreRemovedAndChosenAfterTheFolderOfTheListMoved(t *testing.T) {
	list := newMovableList(t)
	garden := domain.Vault{ID: "01AAA", Name: "Garden", Path: filepath.Join(list.folder, "vaults", "Garden")}
	kitchen := domain.Vault{ID: "01BBB", Name: "Kitchen", Path: filepath.Join(list.folder, "vaults", "Kitchen")}
	for _, v := range []domain.Vault{garden, kitchen} {
		if err := list.Save(v); err != nil {
			t.Fatal(err)
		}
	}
	if err := list.RecordOpened(kitchen.ID); err != nil {
		t.Fatal(err)
	}

	list.move(t)

	garden.Path = filepath.Join(list.folder, "vaults", "Garden")
	if err := list.Remove(kitchen.ID); err != nil {
		t.Fatal(err)
	}
	if got, found, err := list.GetLastVault(); err != nil || found {
		t.Errorf("last = %v %v %v after its vault was removed, want nothing", got, found, err)
	}
	if err := list.RecordOpened(garden.ID); err != nil {
		t.Fatal(err)
	}
	if got, found, err := list.GetLastVault(); err != nil || !found || got != garden {
		t.Errorf("last = %v %v %v, want %v", got, found, err, garden)
	}
	expectVaults(t, list.VaultRegistry, garden)
}

func TestConcurrentWritesLoseNothing(t *testing.T) {
	// Every write rewrites the whole file, so two of them starting from the same
	// list is one list saved. The palette, the agent's tools and the command
	// line all write here.
	const each = 10
	r := newRegistry(t)
	for i := range each {
		if err := r.Save(domain.Vault{ID: domain.VaultID(fmt.Sprintf("01OLD%02d", i)), Name: fmt.Sprintf("old %d", i), Path: fmt.Sprintf("/old/%d", i)}); err != nil {
			t.Fatal(err)
		}
	}

	var writing sync.WaitGroup
	errs := make(chan error, 2*each)
	for i := range each {
		writing.Add(2)
		go func() {
			defer writing.Done()
			errs <- r.Save(domain.Vault{ID: domain.VaultID(fmt.Sprintf("01NEW%02d", i)), Name: fmt.Sprintf("new %d", i), Path: fmt.Sprintf("/new/%d", i)})
		}()
		go func() {
			defer writing.Done()
			errs <- r.Remove(domain.VaultID(fmt.Sprintf("01OLD%02d", i)))
		}()
	}
	writing.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}

	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, v := range got {
		names = append(names, string(v.ID))
	}
	slices.Sort(names)
	var want []string
	for i := range each {
		want = append(want, fmt.Sprintf("01NEW%02d", i))
	}
	if !slices.Equal(names, want) {
		t.Errorf("the list holds %v, want %v", names, want)
	}
}

func TestWriteDoesNotLeaveATemporaryFilePrior(t *testing.T) {
	dir := t.TempDir()
	r := appstate.OpenAt(filepath.Join(dir, "vaults.json"))
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "x", Path: "/x"}); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory holds %v, want only the registry", entries)
	}
}

// Two processes hold the registry at one path. Each write takes a temporary
// name of its own, so each of them renames a file it wrote whole.
func TestTheRegistryConsumesATemporaryNameOfItsOwn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vaults.json")
	// The name a shared temporary would take, occupied by another writer.
	if err := os.Mkdir(path+".tmp", 0o755); err != nil {
		t.Fatal(err)
	}

	r := appstate.OpenAt(path)
	if err := r.Save(domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}); err != nil {
		t.Fatal(err)
	}
	got, err := r.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].ID != "01AAA" {
		t.Errorf("the list holds %+v", got)
	}
}

func TestAFailedSavePreservesTheOldRegistryIntact(t *testing.T) {
	// The registry is the one thing here whose loss costs the user manual work,
	// so a half-written file is the failure worth defending against. The write
	// goes through a temporary file and a rename; this makes the temporary write
	// fail and checks that what was already there survived.
	dir := t.TempDir()
	path := filepath.Join(dir, "vaults.json")
	r := appstate.OpenAt(path)

	original := domain.Vault{ID: "01AAA", Name: "personal", Path: "/notes"}
	if err := r.Save(original); err != nil {
		t.Fatal(err)
	}

	// A folder nothing may be written into: the temporary file is never made
	// and the rename never happens.
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0o700); err != nil {
			t.Error(err)
		}
	})
	if probe, err := os.CreateTemp(dir, "probe"); err == nil {
		testsupport.Close(t, probe)
		t.Skip("this account writes into a folder it has no leave to write into")
	}

	if err := r.Save(domain.Vault{ID: "01BBB", Name: "work", Path: "/work"}); err == nil {
		t.Fatal("a save that could not write reported success")
	}

	after, err := r.List()
	if err != nil {
		t.Fatalf("the registry is unreadable after a failed save: %v", err)
	}
	if len(after) != 1 || after[0] != original {
		t.Errorf("the previous registry did not survive: %+v", after)
	}
}
