package vault_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/appstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultfolder"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	vaults "github.com/jiva-studio/numen/libs/core/kernel/usecase/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

type copyRemoval struct {
	remove   *vaults.RemoveVaultCopy
	provider *fakeProvider
	index    *indexRows
	registry *appstate.VaultRegistry
}

func newCopyRemoval(registry *appstate.VaultRegistry) copyRemoval {
	provider, index := &fakeProvider{}, &indexRows{}
	remove := vaults.NewRemoveVaultCopy(registry, vaultreader.Identity{}, provider, vaultfolder.Folders{}, vaults.NewUnregister(registry, registry, index))
	return copyRemoval{remove: remove, provider: provider, index: index, registry: registry}
}

func (c copyRemoval) isListed(t *testing.T, id domain.VaultID) bool {
	t.Helper()
	_, found, err := c.registry.FindVault(string(id))
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func writeNote(t *testing.T, v domain.Vault, name string) string {
	t.Helper()
	path := filepath.Join(v.Path, name)
	if err := os.WriteFile(path, []byte("# Soup\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRemoveVaultCopyDisconnectsTheVaultDeletesItsFolderAndForgetsIt(t *testing.T) {
	t.Parallel()
	showing, removed, registry := twoVaults(t)
	writeNote(t, removed, "Soup.md")
	c := newCopyRemoval(registry)

	err := c.remove.Execute(t.Context(), string(removed.ID), showing.ID)

	if err != nil {
		t.Fatal(err)
	}
	if len(c.provider.disconnected) != 1 || c.provider.disconnected[0] != removed.ID {
		t.Errorf("the provider disconnected %v, want %s", c.provider.disconnected, removed.ID)
	}
	if _, err := os.Stat(removed.Path); !os.IsNotExist(err) {
		t.Errorf("the folder of the vault is still there: %v", err)
	}
	if c.isListed(t, removed.ID) || len(c.index.unregistered) != 1 || c.index.unregistered[0] != removed.ID {
		t.Errorf("the vault is still known: listed %v, unregistered %v", c.isListed(t, removed.ID), c.index.unregistered)
	}
	if !c.isListed(t, showing.ID) {
		t.Error("the other vault left the list")
	}
}

func TestRemoveVaultCopyChangesNothingWhenTheProviderRefuses(t *testing.T) {
	t.Parallel()
	showing, removed, registry := twoVaults(t)
	note := writeNote(t, removed, "Soup.md")
	c := newCopyRemoval(registry)
	c.provider.disconnectError = errors.New("changes of the vault have not reached the cloud")

	err := c.remove.Execute(t.Context(), string(removed.ID), showing.ID)

	if !errors.Is(err, c.provider.disconnectError) {
		t.Errorf("error is %v, want the refusal of the provider", err)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the note of the vault is gone: %v", err)
	}
	if !c.isListed(t, removed.ID) || len(c.index.unregistered) != 0 {
		t.Errorf("the vault left: listed %v, unregistered %v", c.isListed(t, removed.ID), c.index.unregistered)
	}
}

func TestRemoveVaultCopyRefusesTheShownVaultAndTheLastVaultBeforeAskingTheProvider(t *testing.T) {
	t.Parallel()
	showing, _, registry := twoVaults(t)
	c := newCopyRemoval(registry)

	shownErr := c.remove.Execute(t.Context(), string(showing.ID), showing.ID)
	add, onlyRegistry := newAdd(t)
	only, err := add.Execute(folder(t, "kitchen"), "")
	if err != nil {
		t.Fatal(err)
	}
	last := newCopyRemoval(onlyRegistry)
	lastErr := last.remove.Execute(t.Context(), string(only.ID), "")

	if !errors.Is(shownErr, vaultdomain.ErrShowing) {
		t.Errorf("the shown vault: error is %v, want ErrShowing", shownErr)
	}
	if !errors.Is(lastErr, vaultdomain.ErrLastVault) {
		t.Errorf("the last vault: error is %v, want ErrLastVault", lastErr)
	}
	if len(c.provider.disconnected)+len(last.provider.disconnected) != 0 {
		t.Errorf("the provider was asked: %v, %v", c.provider.disconnected, last.provider.disconnected)
	}
	if _, err := os.Stat(showing.Path); err != nil {
		t.Errorf("the folder of the shown vault is gone: %v", err)
	}
}

func TestRemoveVaultCopyRefusesAFolderWithoutTheIdentityOfTheVault(t *testing.T) {
	t.Parallel()
	showing, removed, registry := twoVaults(t)
	note := writeNote(t, removed, "Soup.md")
	if err := os.RemoveAll(filepath.Join(removed.Path, ".numen")); err != nil {
		t.Fatal(err)
	}
	c := newCopyRemoval(registry)

	err := c.remove.Execute(t.Context(), string(removed.ID), showing.ID)

	if !errors.Is(err, vaultdomain.ErrUnreadable) {
		t.Errorf("error is %v, want ErrUnreadable", err)
	}
	if _, err := os.Stat(note); err != nil {
		t.Errorf("the note in the folder is gone: %v", err)
	}
	if len(c.provider.disconnected) != 0 {
		t.Errorf("the provider was asked: %v", c.provider.disconnected)
	}
}

func TestRemoveVaultCopyForgetsAVaultWhoseFolderIsMissing(t *testing.T) {
	t.Parallel()
	showing, removed, registry := twoVaults(t)
	if err := os.RemoveAll(removed.Path); err != nil {
		t.Fatal(err)
	}
	c := newCopyRemoval(registry)

	err := c.remove.Execute(t.Context(), string(removed.ID), showing.ID)

	if err != nil {
		t.Fatal(err)
	}
	if c.isListed(t, removed.ID) || len(c.provider.disconnected) != 1 {
		t.Errorf("listed %v, disconnected %v; want the vault forgotten and disconnected", c.isListed(t, removed.ID), c.provider.disconnected)
	}
}
