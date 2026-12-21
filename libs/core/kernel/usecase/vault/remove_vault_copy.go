package vault

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/edit"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// FolderDeleter deletes the folder of a vault from this device.
type FolderDeleter interface {
	// DeleteFolder deletes the folder and everything it holds. A folder that is not there is no error.
	DeleteFolder(path string) error
}

// RemoveVaultCopy removes from this device a vault a remote vault is connected to. The remote vault keeps every note
// of it, so the folder is deleted, not moved to the trash.
type RemoveVaultCopy struct {
	lookup     vaultport.VaultLookup
	identity   vaultport.VaultIdentity
	provider   RemoteVaultProvider
	folders    FolderDeleter
	unregister Unregister
}

// NewRemoveVaultCopy returns the use case over the list of vaults, the identity folders carry, the provider of remote
// vaults, the folders of this device and the Unregister that takes a vault off the list and out of the index.
func NewRemoveVaultCopy(
	lookup vaultport.VaultLookup, identity vaultport.VaultIdentity, provider RemoteVaultProvider, folders FolderDeleter, unregister Unregister,
) *RemoveVaultCopy {
	return &RemoveVaultCopy{lookup: lookup, identity: identity, provider: provider, folders: folders, unregister: unregister}
}

// Execute disconnects the vault with the id from its remote vault, deletes its folder and takes it off the list and out
// of the index. The vault the window shows, the last vault, a folder that carries another identity and a vault the
// provider does not disconnect are refused before anything changes.
func (u *RemoveVaultCopy) Execute(ctx context.Context, id string, showing domain.VaultID) error {
	v, err := vaultdomain.FindByName(id, u.lookup.FindVault)
	if err != nil {
		return err
	}
	if v.ID == showing {
		return domain.NewDetailError(fmt.Sprintf("%s is the vault the window shows", v.Name), vaultdomain.ErrShowing)
	}
	if err := keepTheLastVault(u.unregister.vaults, v); err != nil {
		return err
	}
	isThere, err := u.checkFolder(v)
	if err != nil {
		return err
	}
	if err := u.provider.DisconnectRemoteVault(ctx, v.ID); err != nil {
		return err
	}
	if isThere {
		if err := u.folders.DeleteFolder(v.Path); err != nil {
			return err
		}
	}
	return u.unregister.Execute(ctx, v)
}

// checkFolder reports whether the folder of the vault is there, and refuses a folder that no longer carries the vault.
func (u *RemoveVaultCopy) checkFolder(v domain.Vault) (bool, error) {
	err := u.identity.CheckReadable(v.Path)
	if errors.Is(err, edit.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, domain.NewDetailError(fmt.Sprintf("%s cannot be read as a vault: %v", v.Path, err), vaultdomain.ErrUnreadable, err)
	}
	carried, carriesOne, err := u.identity.GetVaultID(v.Path)
	if err != nil {
		return false, err
	}
	if !carriesOne || carried != v.ID {
		return false, domain.NewDetailError(fmt.Sprintf("%s is no longer the vault %s; the folder is not deleted", v.Path, v.Name), vaultdomain.ErrUnreadable)
	}
	return true, nil
}
