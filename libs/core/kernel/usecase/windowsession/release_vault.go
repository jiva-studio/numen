package windowsession

import (
	"context"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ReleaseVault makes a vault that a plugin manages an ordinary vault, which anyone may write. The vault stays on the list,
// and a window that shows it goes on showing it.
type ReleaseVault struct {
	vaults  vaultport.VaultList
	saver   vaultport.VaultSaver
	runtime *Runtime
	changes Changes
}

// NewReleaseVault makes the use case over the list this installation keeps, the runtime of the window and the feed of the changes.
func NewReleaseVault(vaults vaultport.VaultList, saver vaultport.VaultSaver, runtime *Runtime, changes Changes) ReleaseVault {
	return ReleaseVault{vaults: vaults, saver: saver, runtime: runtime, changes: changes}
}

// Execute releases the vault in the folder at root when the plugin that calls manages it, and returns false for any other folder.
func (u ReleaseVault) Execute(ctx context.Context, root string) (domain.Vault, bool, error) {
	v, isManaged, err := u.findManagedVault(root, vaultdomain.GetCaller(ctx))
	if err != nil || !isManaged {
		return domain.Vault{}, false, err
	}
	v.ManagedBy = ""
	if err := u.saver.Save(v); err != nil {
		return domain.Vault{}, false, err
	}
	u.runtime.updateVault(v, u.changes)
	return v, true, nil
}

func (u ReleaseVault) findManagedVault(root, pluginID string) (domain.Vault, bool, error) {
	if pluginID == "" {
		return domain.Vault{}, false, nil
	}
	listed, err := u.vaults.List()
	if err != nil {
		return domain.Vault{}, false, err
	}
	for _, v := range listed {
		if v.Path == root && v.ManagedBy == pluginID {
			return v, true, nil
		}
	}
	return domain.Vault{}, false, nil
}
