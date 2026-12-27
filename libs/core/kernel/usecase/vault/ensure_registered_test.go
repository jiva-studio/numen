package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newEnsure(t *testing.T, registry *appstate.VaultRegistry) vaults.EnsureRegistered {
	t.Helper()
	identity := vaultreader.Identity{}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))
	return vaults.NewEnsureRegistered(identity, registry, add, registry)
}

func TestEnsureRegistered_ReturnsAFolderOnTheListAsItIs(t *testing.T) {
	t.Parallel()
	add, registry := newAdd(t)
	root := folder(t, "orchard")
	listed, err := add.Execute(root, "")
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}

	got, err := newEnsure(t, registry).Execute(link, "other", true)

	if err != nil || got.ID != listed.ID {
		t.Fatalf("got %+v (%v), want the vault %+v", got, err, listed)
	}
	if all, err := registry.List(); err != nil || len(all) != 1 {
		t.Errorf("the list holds %d vaults, want 1", len(all))
	}
	if _, isRecorded, err := registry.GetLastVault(); err != nil || isRecorded {
		t.Error("a vault on the list was recorded as opened")
	}
}

func TestEnsureRegistered_AddsAFolderMissingFromTheList(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	root := folder(t, "orchard")

	got, err := newEnsure(t, registry).Execute(root, "numen", false)

	if err != nil || got.Name != "numen" {
		t.Fatalf("got %+v (%v), want a vault called numen", got, err)
	}
	if all, err := registry.List(); err != nil || len(all) != 1 {
		t.Errorf("the list holds %d vaults, want 1", len(all))
	}
	if _, isRecorded, err := registry.GetLastVault(); err != nil || isRecorded {
		t.Error("a vault was recorded as opened without being asked")
	}
}

func TestEnsureRegistered_RecordsAnAddedVaultWhenAsked(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)

	got, err := newEnsure(t, registry).Execute(folder(t, "pond"), "", true)
	if err != nil {
		t.Fatal(err)
	}

	if last, isRecorded, err := registry.GetLastVault(); err != nil || !isRecorded || last.ID != got.ID {
		t.Errorf("the vault opened last is %+v, want %+v", last, got)
	}
}

type failingRecorder struct{ err error }

func (r failingRecorder) RecordOpened(domain.VaultID) error { return r.err }

func TestEnsureRegisteredAddsNothingWhenTheLookupFails(t *testing.T) {
	t.Parallel()
	registry := registryAt(t)
	identity := vaultreader.Identity{}
	add := vaults.NewAdd(identity, registry, registry, registry, testsupport.NewClock(), fixedHome(filepath.Join(t.TempDir(), "home")))
	ensure := vaults.NewEnsureRegistered(identity, failingRegistry{VaultRegistry: registry, find: errFailed}, add, registry)

	_, err := ensure.Execute(folder(t, "pond"), "", false)

	if !errors.Is(err, errFailed) {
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
	ensure := vaults.NewEnsureRegistered(identity, registry, add, failingRecorder{err: errFailed})

	_, err := ensure.Execute(folder(t, "pond"), "", true)

	if !errors.Is(err, errFailed) {
		t.Errorf("the error is %v, want the one of the recorder", err)
	}
}
