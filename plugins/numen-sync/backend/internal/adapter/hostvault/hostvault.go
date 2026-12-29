// Package hostvault is the vaults of the installation, reached through the host.
package hostvault

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Vaults are the vaults of the installation, their files and their store folders.
type Vaults struct {
	client *host.Host
	store  *host.StoreClient
	names  ports.Names
}

// indexedNotes indexes a vault through its vault client and removes its notes through its note client.
type indexedNotes struct {
	vault *host.VaultClient
	notes *host.NoteClient
}

// New returns the vaults served by the clients of the host, with the names of their notes put by names.
func New(client *host.Host, store *host.StoreClient, names ports.Names) *Vaults {
	return &Vaults{client: client, store: store, names: names}
}

// GetVaults lists every vault of the installation.
func (v *Vaults) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	return v.client.Vaults.GetVaults(ctx)
}

// GetVault returns the vault the window shows, and host.ErrNoVault when it shows none.
func (v *Vaults) GetVault(ctx context.Context) (domain.Vault, error) {
	return v.client.Vaults.GetVault(ctx)
}

// AddVault adds the folder as a vault anyone may write, also when this plugin manages the vault in it.
func (v *Vaults) AddVault(ctx context.Context, path, name string) (domain.Vault, error) {
	return v.client.Vaults.AddVault(ctx, path, name)
}

func (v *Vaults) GetFiles(id domain.VaultID) ports.Files {
	return v.names.GetFiles(id, v.client.Files.With(id))
}

func (v *Vaults) GetNotes(id domain.VaultID) ports.Notes {
	return v.names.GetNotes(id, v.client.Files.With(id), indexedNotes{vault: v.client.Vaults.With(id), notes: v.client.Notes.With(id)})
}

// Store returns the store folder of the plugin in the vault.
func (v *Vaults) Store(id domain.VaultID) ports.Store { return v.store.With(id) }

// GetAbsent returns the files of the vault that the device lists and does not hold.
func (v *Vaults) GetAbsent(id domain.VaultID) ports.Absent {
	return v.names.GetAbsent(id, v.client.Files.With(id), v.client.Files.With(id))
}

// GetTransfers returns what the host does with the bytes of the files of the vault.
func (v *Vaults) GetTransfers(id domain.VaultID) ports.Transfers {
	return v.names.GetTransfers(id, v.client.Files.With(id), v.client.Files.With(id))
}

// AddManagedVault adds the folder as a vault that only the plugin with the id managedBy writes.
func (v *Vaults) AddManagedVault(ctx context.Context, path, name, managedBy string) (domain.Vault, error) {
	return v.client.Vaults.AddManagedVault(ctx, path, name, managedBy)
}

// RemoveVault takes the vault off the list of the installation and returns its folder, which stays on the disk.
func (v *Vaults) RemoveVault(ctx context.Context, id domain.VaultID) (string, error) {
	return v.client.Vaults.RemoveVault(ctx, id)
}

// EnsureIndexed asks the host to index the vault and returns the state of the index.
func (n indexedNotes) EnsureIndexed(ctx context.Context) (host.IndexState, error) {
	return n.vault.EnsureIndexed(ctx)
}

// RemoveNotes asks the host to remove the notes at the paths and returns what it did with each.
func (n indexedNotes) RemoveNotes(ctx context.Context, paths []string) ([]host.NoteRemoval, error) {
	return n.notes.RemoveNotes(ctx, paths)
}

// ListVaultData returns the declared entries of the vault, with the files of each.
func (v *Vaults) ListVaultData(ctx context.Context, id domain.VaultID) ([]host.VaultData, error) {
	return v.client.Files.With(id).ListVaultData(ctx)
}
