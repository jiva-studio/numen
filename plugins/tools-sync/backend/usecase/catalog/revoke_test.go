package catalog_test

import (
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/boundarytest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/catalog"
)

func (w *world) newSecondWithTheVault(t *testing.T) *synctest.Computer {
	t.Helper()
	w.first.Connect(t, "Test")
	second := w.newSecond(t)
	second.ConnectExisting(t, "Copy", w.first.Link(t, "Test").RemoteVaultID)
	return second
}

func TestListRemoteVaults_ListsTheVaultOfAComputerRevokedWithTheCatalogBoundary(t *testing.T) {
	w := newWorld(t)
	second := w.newSecondWithTheVault(t)
	boundarytest.RevokeWithBoundaries(t, w.words, w.first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second)}, second)

	vaults, err := catalog.NewListRemoteVaults(second.CatalogDeps()).Execute(t.Context())

	if err != nil || len(vaults) != 1 || vaults[0].Name != "Test" || !vaults[0].IsConnected {
		t.Errorf("remote vaults = %+v, error = %v, want the vault Test that the revoked computer made, connected", vaults, err)
	}
}

func TestRenameRemoteVault_RenamesAVaultOfAComputerRevokedWithTheCatalogBoundary(t *testing.T) {
	w := newWorld(t)
	second := w.newSecondWithTheVault(t)
	boundarytest.RevokeWithBoundaries(t, w.words, w.first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second)}, second)
	if _, err := second.Vaults.RenameVault(t.Context(), "Copy", "Work"); err != nil {
		t.Fatal(err)
	}

	renamed, err := catalog.NewRenameRemoteVault(second.CatalogDeps()).Execute(t.Context(), "Copy")

	if err != nil || !renamed {
		t.Fatalf("renamed = %v, error = %v, want the rename appended", renamed, err)
	}
	if vaults := listRemote(t, second); len(vaults) != 1 || vaults[0].Name != "Work" {
		t.Errorf("remote vaults = %+v, want the vault named Work", vaults)
	}
}

func TestListRemoteVaults_RefusesAnEntryTheRevokedComputerAppendedPastItsBoundary(t *testing.T) {
	w := newWorld(t)
	second := w.newSecondWithTheVault(t)
	boundarytest.RevokeWithBoundaries(t, w.words, w.first, []identity.LogPosition{boundarytest.GetCatalogBoundary(t, second)}, second)
	if _, err := w.first.Vaults.RenameVault(t.Context(), "Test", "Stolen"); err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.NewRenameRemoteVault(w.first.CatalogDeps()).Execute(t.Context(), "Test"); err != nil {
		t.Fatal(err)
	}

	_, err := catalog.NewListRemoteVaults(second.CatalogDeps()).Execute(t.Context())

	if !errors.Is(err, catalog.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog for the rename the revoked computer signed after its boundary", err)
	}
}

func TestListRemoteVaults_RefusesTheCatalogOfAComputerRevokedWithoutBoundaries(t *testing.T) {
	w := newWorld(t)
	second := w.newSecondWithTheVault(t)
	boundarytest.RevokeWithBoundaries(t, w.words, w.first, nil, second)

	_, err := catalog.NewListRemoteVaults(second.CatalogDeps()).Execute(t.Context())

	if !errors.Is(err, catalog.ErrInvalidCatalog) {
		t.Errorf("error = %v, want ErrInvalidCatalog", err)
	}
}
