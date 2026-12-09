package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/text/unicode/norm"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type fixedHome string

func (h fixedHome) GetHomeFolder() (string, error) { return string(h), nil }

type failingHome struct{ err error }

func (h failingHome) GetHomeFolder() (string, error) { return "", h.err }

func newAdd(t *testing.T) (vaults.Add, *appstate.VaultRegistry) {
	t.Helper()
	return newAddWithHome(t, fixedHome(filepath.Join(t.TempDir(), "home")))
}

func newAddWithHome(t *testing.T, home vaults.HomeFolder) (vaults.Add, *appstate.VaultRegistry) {
	t.Helper()
	registry := registryAt(t)
	return vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, testsupport.NewClock(), home), registry
}

func registryAt(t *testing.T) *appstate.VaultRegistry {
	t.Helper()
	return appstate.OpenAt(filepath.Join(t.TempDir(), "state", "vaults.json"))
}

func folder(t *testing.T, name string) string {
	t.Helper()
	pos := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(pos, 0o755); err != nil {
		t.Fatal(err)
	}
	return pos
}

func TestANameAnotherVaultHasGetsANumber(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	var names []string
	for range 3 {
		v, err := add.Execute(folder(t, "notes"), "")
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, v.Name)
	}
	want := []string{"notes", "notes 2", "notes 3"}
	for i, name := range want {
		if names[i] != name {
			t.Errorf("the vaults are called %v, want %v", names, want)
			break
		}
	}

	recognized, err := registry.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 3 {
		t.Errorf("the list holds %d vaults, want 3", len(recognized))
	}
}

func TestANameIsTakenWhateverItsCaseAndComposition(t *testing.T) {
	t.Parallel()
	// A folder name from a file picker arrives decomposed and the same name
	// typed at a command line arrives composed.
	add, _ := newAdd(t)
	if _, err := add.Execute(folder(t, "first"), norm.NFC.String("Café")); err != nil {
		t.Fatal(err)
	}
	v, err := add.Execute(folder(t, "second"), norm.NFD.String("café"))
	if err != nil {
		t.Fatal(err)
	}
	if v.Name != norm.NFD.String("café")+" 2" {
		t.Errorf("the second vault is called %q, want the taken name numbered", v.Name)
	}
}

func TestAVaultInsideAnotherIsRefused(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	outer := folder(t, "outer")
	if _, err := add.Execute(outer, ""); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(outer, "projects", "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := add.Execute(inner, ""); !errors.Is(err, domain.ErrOverlaps) {
		t.Errorf("a folder inside a vault was answered %v", err)
	}
	if _, carriesOne, err := (vaultreader.Identity{}).GetVaultID(inner); err != nil || carriesOne {
		t.Errorf("the rejected folder was given an identity: %v %v", carriesOne, err)
	}
}

func TestAVaultContainingAnotherIsRefused(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	outer := folder(t, "outer")
	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := add.Execute(inner, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := add.Execute(outer, ""); !errors.Is(err, domain.ErrOverlaps) {
		t.Errorf("a folder holding a vault was answered %v", err)
	}
}

func TestAFolderReachedThroughASymlinkIsTheFolderItself(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	target := folder(t, "notes")
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}

	first, err := add.Execute(resolved, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := add.Execute(link, "")
	if err != nil {
		t.Fatalf("the same folder under two names: %v", err)
	}
	if second.Path != resolved {
		t.Errorf("added at %s, want %s", second.Path, resolved)
	}
	if second.ID != first.ID {
		t.Errorf("one folder carries two identities: %s and %s", first.ID, second.ID)
	}

	recognized, err := registry.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 1 {
		t.Errorf("the list holds %v, want one vault", recognized)
	}
}

func TestAPathThatIsNotAbsoluteIsRefused(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)

	if _, err := add.Execute(".", ""); err == nil {
		t.Fatal("a relative path was taken for a vault")
	}
	recognized, err := registry.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(recognized) != 0 {
		t.Errorf("the list holds %v", recognized)
	}
}

func TestAFolderThatIsNotThereIsUnreadable(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)

	_, err := add.Execute(filepath.Join(t.TempDir(), "missing"), "")
	if !errors.Is(err, vaultdomain.ErrUnreadable) {
		t.Fatalf("want ErrUnreadable, got %v", err)
	}
	recognized, recognizedErr := registry.List()
	if recognizedErr != nil {
		t.Fatal(recognizedErr)
	}
	if len(recognized) != 0 {
		t.Errorf("the list holds %v", recognized)
	}
}

func TestAdd_UnreadableVaultIsNotAdded(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name     string
		identity refusingIdentity
		registry func(*appstate.VaultRegistry) refusingRegistry
	}{
		{"the list cannot be read", refusingIdentity{}, func(r *appstate.VaultRegistry) refusingRegistry {
			return refusingRegistry{VaultRegistry: r, list: errRefused}
		}},
		{"the identity cannot be given", refusingIdentity{ensure: errRefused}, func(r *appstate.VaultRegistry) refusingRegistry {
			return refusingRegistry{VaultRegistry: r}
		}},
		{"the list cannot be searched", refusingIdentity{}, func(r *appstate.VaultRegistry) refusingRegistry {
			return refusingRegistry{VaultRegistry: r, find: errRefused}
		}},
		{"the list cannot be written", refusingIdentity{}, func(r *appstate.VaultRegistry) refusingRegistry {
			return refusingRegistry{VaultRegistry: r, save: errRefused}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// A folder of its own: the vault configuration is written into it.
			root := folder(t, "notes")
			inner := registryAt(t)
			refusing := tc.registry(inner)
			add := vaults.NewAdd(tc.identity, refusing, refusing, refusing, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))

			_, err := add.Execute(root, "")
			if !errors.Is(err, errRefused) {
				t.Fatalf("want the rejection back, got %v", err)
			}
			recognized, recognizedErr := inner.List()
			if recognizedErr != nil {
				t.Fatal(recognizedErr)
			}
			if len(recognized) != 0 {
				t.Errorf("the list holds %v", recognized)
			}
		})
	}
}

// A folder copied with the identity inside it is a second folder claiming the
// first one's identity.
func TestACopyOfAVaultIsRefusedAndAMoveIsFollowed(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	original := folder(t, "notes")
	first, err := add.Execute(original, "")
	if err != nil {
		t.Fatal(err)
	}

	copied := filepath.Join(t.TempDir(), "copy")
	if err := os.CopyFS(copied, os.DirFS(original)); err != nil {
		t.Fatal(err)
	}
	if _, err := add.Execute(copied, ""); !errors.Is(err, vaultdomain.ErrCopy) {
		t.Fatalf("want ErrCopy, got %v", err)
	}
	recognized, recognizedErr := registry.List()
	if recognizedErr != nil {
		t.Fatal(recognizedErr)
	}
	if len(recognized) != 1 || recognized[0].Path != first.Path {
		t.Errorf("the list holds %v, want the original only", recognized)
	}

	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(original, moved); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(copied); err != nil {
		t.Fatal(err)
	}
	v, err := add.Execute(moved, "")
	if err != nil {
		t.Fatal(err)
	}
	if v.ID != first.ID {
		t.Errorf("the moved folder is %s, want %s", v.ID, first.ID)
	}
}

func TestAnOldLocationThatCannotBeReadStopsTheAdd(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	home := fixedHome(filepath.Join(t.TempDir(), "home"))
	first, err := vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, testsupport.NewClock(), home).Execute(folder(t, "old"), "")
	if err != nil {
		t.Fatal(err)
	}
	identity := refusingIdentity{
		ensureAs: first.ID,
		vaultID: func(string) (domain.VaultID, bool, error) {
			return "", false, errRefused
		},
	}

	_, err = vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), home).Execute(folder(t, "moved"), "")
	if !errors.Is(err, errRefused) {
		t.Fatalf("want the rejection back, got %v", err)
	}
}

func TestAnUnreadableFolderKeepsTheCauseInTheError(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	home := fixedHome(filepath.Join(t.TempDir(), "home"))
	add := vaults.NewAdd(refusingIdentity{checkReadable: errRefused}, registry, registry, registry, testsupport.NewClock(), home)

	_, err := add.Execute(folder(t, "notes"), "")
	if !errors.Is(err, vaultdomain.ErrUnreadable) || !errors.Is(err, errRefused) {
		t.Fatalf("want both the sentinel and the cause, got %v", err)
	}
}

// A copy exists only when the old location still carries this identity.
func TestAnOldLocationThatIsNotThisVaultAnyMoreIsAMove(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		does bool
		id   domain.VaultID
	}{
		{"carries another identity", true, "01OTHER"},
		{"carries none", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			registry := registryAt(t)
			home := fixedHome(filepath.Join(t.TempDir(), "home"))
			first, err := vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, testsupport.NewClock(), home).Execute(folder(t, "old"), "")
			if err != nil {
				t.Fatal(err)
			}
			identity := refusingIdentity{
				ensureAs: first.ID,
				vaultID: func(string) (domain.VaultID, bool, error) {
					return tc.id, tc.does, nil
				},
			}
			moved, err := filepath.EvalSymlinks(folder(t, "moved"))
			if err != nil {
				t.Fatal(err)
			}

			v, err := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), home).Execute(moved, "")
			if err != nil {
				t.Fatal(err)
			}
			if v.Path != moved || v.ID != first.ID {
				t.Errorf("got %+v, want the vault at %s", v, moved)
			}
		})
	}
}

func TestAddOfFolderInsideVaultReturnsOnlyOverlapText(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	outer := folder(t, "outer")
	if _, err := add.Execute(outer, "Rivers"); err != nil {
		t.Fatal(err)
	}
	inner := filepath.Join(outer, "deltas")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}

	_, err := add.Execute(inner, "")

	if !errors.Is(err, domain.ErrOverlaps) {
		t.Fatalf("a folder inside a vault returned %v, want ErrOverlaps", err)
	}
	named := vaultreader.Identity{}.GetName(inner)
	if want := named + " is inside the vault Rivers; a vault cannot be inside another vault"; err.Error() != want {
		t.Errorf("a folder inside a vault returned %q, want %q", err.Error(), want)
	}
}

func TestAddOfFolderContainingVaultReturnsOnlyOverlapText(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	outer := folder(t, "outer")
	inner := filepath.Join(outer, "deltas")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := add.Execute(inner, "Deltas"); err != nil {
		t.Fatal(err)
	}

	_, err := add.Execute(outer, "")

	if !errors.Is(err, domain.ErrOverlaps) {
		t.Fatalf("a folder containing a vault returned %v, want ErrOverlaps", err)
	}
	named := vaultreader.Identity{}.GetName(outer)
	if want := named + " contains the vault Deltas; a vault cannot contain another vault"; err.Error() != want {
		t.Errorf("a folder containing a vault returned %q, want %q", err.Error(), want)
	}
}

func TestAddRefusesAHiddenFolderOfTheHome(t *testing.T) {
	t.Parallel()
	home := folder(t, "home")
	for _, rel := range []string{".ssh", ".aws", ".config", filepath.Join(".config", "gcloud"), filepath.Join(".ssh", "keys")} {
		t.Run(rel, func(t *testing.T) {
			t.Parallel()
			target := filepath.Join(home, rel)
			if err := os.MkdirAll(target, 0o755); err != nil {
				t.Fatal(err)
			}
			add, registry := newAddWithHome(t, fixedHome(home))

			_, err := add.Execute(target, "")
			if !errors.Is(err, vaultdomain.ErrInvalidPath) {
				t.Fatalf("adding %s returned %v, want ErrInvalidPath", target, err)
			}
			if _, carriesOne, idErr := (vaultreader.Identity{}).GetVaultID(target); idErr != nil || carriesOne {
				t.Errorf("the rejected folder %s was given an identity: %v %v", target, carriesOne, idErr)
			}
			recognized, listErr := registry.List()
			if listErr != nil {
				t.Fatal(listErr)
			}
			if len(recognized) != 0 {
				t.Errorf("the list holds %v, want empty", recognized)
			}
		})
	}
}

func TestAddRefusesTheHomeFolderItself(t *testing.T) {
	t.Parallel()
	home := folder(t, "home")
	add, registry := newAddWithHome(t, fixedHome(home))

	_, err := add.Execute(home, "")
	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Fatalf("adding home %s returned %v, want ErrInvalidPath", home, err)
	}
	recognized, listErr := registry.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(recognized) != 0 {
		t.Errorf("the list holds %v, want empty", recognized)
	}
}

func TestAddRefusesRootAndSystemFolders(t *testing.T) {
	t.Parallel()
	var targets []string
	if runtime.GOOS == "windows" {
		drive := filepath.VolumeName(t.TempDir()) + `\`
		targets = []string{drive, filepath.Join(drive, "Windows")}
	} else {
		targets = []string{"/", "/etc"}
	}
	for _, target := range targets {
		t.Run(target, func(t *testing.T) {
			t.Parallel()
			add, registry := newAdd(t)

			_, err := add.Execute(target, "")
			if !errors.Is(err, vaultdomain.ErrInvalidPath) {
				t.Fatalf("adding %s returned %v, want ErrInvalidPath", target, err)
			}
			recognized, listErr := registry.List()
			if listErr != nil {
				t.Fatal(listErr)
			}
			if len(recognized) != 0 {
				t.Errorf("the list holds %v, want empty", recognized)
			}
		})
	}
}

func TestAddRefusesASymlinkToAHiddenHomeFolder(t *testing.T) {
	t.Parallel()
	home := folder(t, "home")
	sshDir := filepath.Join(home, ".ssh")
	if err := os.MkdirAll(sshDir, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "link")
	if err := os.Symlink(sshDir, link); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}
	add, registry := newAddWithHome(t, fixedHome(home))

	_, err := add.Execute(link, "")
	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Fatalf("adding symlink %s to %s returned %v, want ErrInvalidPath", link, sshDir, err)
	}
	recognized, listErr := registry.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(recognized) != 0 {
		t.Errorf("the list holds %v, want empty", recognized)
	}
}

func TestAddRefusesAHiddenFolderWhenHomeIsASymlink(t *testing.T) {
	t.Parallel()
	realHome := folder(t, "real-home")
	sshDir := filepath.Join(realHome, ".ssh")
	if err := os.MkdirAll(sshDir, 0o755); err != nil {
		t.Fatal(err)
	}
	linkHome := filepath.Join(t.TempDir(), "link-home")
	if err := os.Symlink(realHome, linkHome); err != nil {
		t.Skipf("this machine does not make symlinks: %v", err)
	}
	add, _ := newAddWithHome(t, fixedHome(linkHome))

	_, err := add.Execute(sshDir, "")
	if !errors.Is(err, vaultdomain.ErrInvalidPath) {
		t.Fatalf("adding %s with symlinked home %s returned %v, want ErrInvalidPath", sshDir, linkHome, err)
	}
}

func TestAddAllowsAnOrdinaryFolderUnderHome(t *testing.T) {
	t.Parallel()
	home := folder(t, "home")
	vaultDir := filepath.Join(home, "Notes", "Vault")
	if err := os.MkdirAll(vaultDir, 0o755); err != nil {
		t.Fatal(err)
	}
	add, registry := newAddWithHome(t, fixedHome(home))

	got, err := add.Execute(vaultDir, "")
	if err != nil {
		t.Fatalf("adding %s returned %v, want nil", vaultDir, err)
	}
	if got.Name != "Vault" {
		t.Errorf("got vault name %q, want %q", got.Name, "Vault")
	}
	recognized, listErr := registry.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(recognized) != 1 {
		t.Errorf("the list holds %d vaults, want 1", len(recognized))
	}
}

func TestAddStopsWhenHomeFolderCannotBeRead(t *testing.T) {
	t.Parallel()
	add, registry := newAddWithHome(t, failingHome{err: errRefused})

	_, err := add.Execute(folder(t, "notes"), "")
	if !errors.Is(err, errRefused) {
		t.Fatalf("want %v, got %v", errRefused, err)
	}
	recognized, listErr := registry.List()
	if listErr != nil {
		t.Fatal(listErr)
	}
	if len(recognized) != 0 {
		t.Errorf("the list holds %v, want empty", recognized)
	}
}
