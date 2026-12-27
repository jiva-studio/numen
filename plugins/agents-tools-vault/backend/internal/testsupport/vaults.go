package testsupport

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// AddedVault is the identity of the vault AddVault returns.
const AddedVault = "added-vault"

// Vaults is the list of the vaults of the installation. It returns Err from every call that changes the list, and
// records those calls in Calls. The entries stay as they were set.
type Vaults struct {
	Entries []host.VaultEntry
	Err     error
	Calls   []Call
}

func (v *Vaults) record(ctx context.Context, call ...any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	v.Calls = append(v.Calls, call)
	return v.Err
}

func (v *Vaults) GetVaultList(ctx context.Context) ([]host.VaultEntry, error) {
	return v.Entries, ctx.Err()
}

func (v *Vaults) AddVault(ctx context.Context, root, name string) (domain.Vault, error) {
	return domain.Vault{ID: AddedVault, Name: name, Path: root}, v.record(ctx, "AddVault", root, name)
}

func (v *Vaults) RenameVault(ctx context.Context, id domain.VaultID, name string) (domain.Vault, error) {
	vault := v.get(id)
	vault.Name = name
	return vault, v.record(ctx, "RenameVault", id, name)
}

func (v *Vaults) OpenVault(ctx context.Context, id domain.VaultID) error {
	return v.record(ctx, "OpenVault", id)
}

func (v *Vaults) get(id domain.VaultID) domain.Vault {
	for _, entry := range v.Entries {
		if entry.ID == id {
			return entry.Vault
		}
	}
	return domain.Vault{}
}

// Select returns the vault with the identity as a call to the host names it.
func (v *Vaults) Select(id domain.VaultID) SelectedVault {
	return SelectedVault{vaults: v, id: id}
}

// SelectedVault is the vault a call names, and the vaults of the installation.
type SelectedVault struct {
	vaults *Vaults
	id     domain.VaultID
}

func (s SelectedVault) GetVault(ctx context.Context) (domain.Vault, error) {
	return s.vaults.get(s.id), ctx.Err()
}

func (s SelectedVault) GetVaults(ctx context.Context) ([]domain.Vault, error) {
	found := make([]domain.Vault, 0, len(s.vaults.Entries))
	for _, entry := range s.vaults.Entries {
		found = append(found, entry.Vault)
	}
	return found, ctx.Err()
}
