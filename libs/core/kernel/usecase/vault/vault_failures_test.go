package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestAManagedVaultIsNotAddedWhenTheIdentityOfItsFolderCannotBeRead(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := refusingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, errRefused }}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))

	_, err := add.ExecuteManaged(folder(t, "Food"), "Food", managingPlugin)

	if !errors.Is(err, errRefused) {
		t.Errorf("the error is %v, want the one of the identity", err)
	}
	if listed, err := registry.List(); err != nil || len(listed) != 0 {
		t.Errorf("the list holds %+v (%v), want nothing", listed, err)
	}
}

func TestANewFolderIsAddedWithoutAskingAnOldLocation(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := refusingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, errRefused }}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))

	if _, err := add.Execute(folder(t, "notes"), ""); err != nil {
		t.Errorf("adding a new folder failed: %v", err)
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
	carriesNone := refusingIdentity{vaultID: func(string) (domain.VaultID, bool, error) { return "", false, nil }}
	again := vaults.NewAdd(carriesNone, registry, registry, registry, testsupport.NewClock(), home)

	added, err := again.ExecuteManaged(to, "Food", "md.numen.tools.backup")

	if err != nil {
		t.Fatal(err)
	}
	if added.ManagedBy != "md.numen.tools.backup" {
		t.Errorf("the vault is managed by %q, want md.numen.tools.backup", added.ManagedBy)
	}
}

type refusingRecorder struct{ err error }

func (r refusingRecorder) RecordOpened(domain.VaultID) error { return r.err }

func TestEnsureRegisteredAddsNothingWhenTheLookupFails(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := vaultreader.Identity{}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))
	ensure := vaults.NewEnsureRegistered(identity, refusingRegistry{VaultRegistry: registry, find: errRefused}, add, registry)

	_, err := ensure.Execute(folder(t, "pond"), "", false)

	if !errors.Is(err, errRefused) {
		t.Errorf("the error is %v, want the one of the lookup", err)
	}
	if listed, err := registry.List(); err != nil || len(listed) != 0 {
		t.Errorf("the list holds %+v (%v), want nothing", listed, err)
	}
}

func TestEnsureRegisteredRecordsNothingWhenTheFolderCannotBeAdded(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)

	missing := filepath.Join(t.TempDir(), "missing")
	for _, isRecordedOpened := range []bool{false, true} {
		if _, err := newEnsure(t, registry).Execute(missing, "", isRecordedOpened); err == nil {
			t.Errorf("a folder that is not there was added (recorded as opened: %v)", isRecordedOpened)
		}
	}
	if _, isRecorded, err := registry.GetLastVault(); err != nil || isRecorded {
		t.Errorf("a vault was recorded as opened (%v)", err)
	}
}

func TestEnsureRegisteredFailsWhenTheVaultOpenedLastCannotBeRecorded(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := vaultreader.Identity{}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))
	ensure := vaults.NewEnsureRegistered(identity, registry, add, refusingRecorder{err: errRefused})

	_, err := ensure.Execute(folder(t, "pond"), "", true)

	if !errors.Is(err, errRefused) {
		t.Errorf("the error is %v, want the one of the recorder", err)
	}
}

type failingConfirmation struct{ err error }

func (c failingConfirmation) ConfirmErase(domain.Vault) (bool, error) { return false, c.err }

func TestAnEraseWhoseConfirmationFailsTouchesNothing(t *testing.T) {
	t.Parallel()
	_, second, registry := twoVaults(t)
	erasing := newErase(registry)

	res, err := vaults.NewEraseByName(registry, erasing.erase).ExecuteByName(t.Context(), second.Name, failingConfirmation{err: errRefused})

	if !errors.Is(err, errRefused) {
		t.Errorf("the error is %v, want the one of the confirmation", err)
	}
	if res.Vault.ID != second.ID || res.IsTrashed {
		t.Errorf("the result is %+v, want the vault %s untouched", res, second.ID)
	}
	if len(erasing.trash.moved) != 0 {
		t.Errorf("the trash took %v", erasing.trash.moved)
	}
}

type answeredConfirmation bool

func (c answeredConfirmation) ConfirmErase(domain.Vault) (bool, error) { return bool(c), nil }

func TestADeclinedEraseReturnsTheVaultAndTouchesNothing(t *testing.T) {
	t.Parallel()
	_, second, registry := twoVaults(t)
	erasing := newErase(registry)

	res, err := vaults.NewEraseByName(registry, erasing.erase).ExecuteByName(t.Context(), second.Name, answeredConfirmation(false))

	if err == nil {
		t.Error("a declined erase reported no error")
	}
	if res.Vault.ID != second.ID || res.IsTrashed {
		t.Errorf("the result is %+v, want the vault %s untouched", res, second.ID)
	}
	if len(erasing.trash.moved) != 0 {
		t.Errorf("the trash took %v", erasing.trash.moved)
	}
}

func TestAListThatCannotBeReadIsNoListOfVaults(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)

	listed, err := vaults.NewListVaults(refusingRegistry{VaultRegistry: registry, list: errRefused}, folders{}).Execute()

	if !errors.Is(err, errRefused) || listed != nil {
		t.Errorf("the list is %+v and the error %v, want no list and the reason", listed, err)
	}
}
