package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const managingPlugin = "md.numen.sync"

func TestAManagedVaultKeepsItsManagerOnTheList(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)

	added, err := add.ExecuteManaged(folder(t, "Food"), "Food", managingPlugin)
	if err != nil {
		t.Fatal(err)
	}

	if added.ManagedBy != managingPlugin {
		t.Errorf("added.ManagedBy = %q, want %q", added.ManagedBy, managingPlugin)
	}
	listed, err := registry.List()
	if err != nil || len(listed) != 1 || listed[0].ManagedBy != managingPlugin {
		t.Errorf("list = %+v, error = %v, want the one vault managed by %s", listed, err, managingPlugin)
	}
}

func TestAnUnmanagedVaultHasNoManager(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)

	if _, err := add.Execute(folder(t, "notes"), ""); err != nil {
		t.Fatal(err)
	}

	listed, err := registry.List()
	if err != nil || len(listed) != 1 || listed[0].ManagedBy != "" {
		t.Errorf("list = %+v, error = %v, want one vault with no manager", listed, err)
	}
}

func TestAManagedVaultStillRefusesAFolderInsideAnotherVault(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	outer := folder(t, "outer")
	if _, err := add.Execute(outer, ""); err != nil {
		t.Fatal(err)
	}

	inner := filepath.Join(outer, "inner")
	if err := os.MkdirAll(inner, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := add.ExecuteManaged(inner, "inner", managingPlugin); !errors.Is(err, domain.ErrOverlaps) {
		t.Errorf("error = %v, want ErrOverlaps", err)
	}
}

func TestAManagedVaultRefusesAFolderThatIsAVaultAlready(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	own := folder(t, "notes")
	if _, err := add.Execute(own, "notes"); err != nil {
		t.Fatal(err)
	}

	_, err := add.ExecuteManaged(own, "notes", managingPlugin)

	if !errors.Is(err, vaultdomain.ErrManagedExisting) {
		t.Errorf("error = %v, want ErrManagedExisting", err)
	}
	listed, listErr := registry.List()
	if listErr != nil || len(listed) != 1 || listed[0].ManagedBy != "" {
		t.Errorf("list = %+v, error = %v, want the vault of the person still unmanaged", listed, listErr)
	}
}

func TestAManagedVaultRefusesAFolderThatCarriesAVaultIdentityOffTheList(t *testing.T) {
	t.Parallel()
	add, _ := newAdd(t)
	own := folder(t, "notes")
	if _, err := add.Execute(own, "notes"); err != nil {
		t.Fatal(err)
	}
	other, _ := newAdd(t)

	_, err := other.ExecuteManaged(own, "notes", managingPlugin)

	if !errors.Is(err, vaultdomain.ErrManagedExisting) {
		t.Errorf("error = %v, want ErrManagedExisting for a folder with an identity of its own", err)
	}
}

func TestAManagedVaultIsNotAddedWhenTheIdentityOfItsFolderCannotBeRead(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := failingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, errFailed }}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))

	_, err := add.ExecuteManaged(folder(t, "Food"), "Food", managingPlugin)

	if !errors.Is(err, errFailed) {
		t.Errorf("the error is %v, want the one of the identity", err)
	}
	if listed, err := registry.List(); err != nil || len(listed) != 0 {
		t.Errorf("the list holds %+v (%v), want nothing", listed, err)
	}
}

func TestAMovedVaultAddedForAnotherPluginIsManagedByThatPlugin(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	home := fixedHome(filepath.Join(t.TempDir(), "home"))
	first := vaults.NewAdd(vaultreader.Identity{}, registry, registry, registry, testsupport.NewClock(), home)
	from := folder(t, "Food")
	if _, err := first.ExecuteManaged(from, "Food", managingPlugin); err != nil {
		t.Fatal(err)
	}
	to := filepath.Join(t.TempDir(), "Food")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	carriesNone := failingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, nil }}
	again := vaults.NewAdd(carriesNone, registry, registry, registry, testsupport.NewClock(), home)

	added, err := again.ExecuteManaged(to, "Food", "md.numen.tools.backup")

	if err != nil {
		t.Fatal(err)
	}
	if added.ManagedBy != "md.numen.tools.backup" {
		t.Errorf("the vault is managed by %q, want md.numen.tools.backup", added.ManagedBy)
	}
}
