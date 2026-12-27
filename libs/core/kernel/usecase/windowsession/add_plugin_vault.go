package windowsession

import (
	"context"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// VaultAdder adds a folder to the list as a vault. A managedBy that is not empty makes it one that only the plugin with
// that id writes.
type VaultAdder interface {
	ExecuteManaged(root, name, managedBy string) (domain.Vault, error)
}

// AddPluginVault adds a folder to the list on behalf of a plugin. The folder of a vault the calling plugin manages, added
// without a manager, becomes an ordinary vault, which anyone may write: it stays on the list under its name, and a window
// that shows it goes on showing it.
type AddPluginVault struct {
	add     VaultAdder
	vaults  vaultport.VaultList
	saver   vaultport.VaultSaver
	runtime *Runtime
	changes Changes
}

// NewAddPluginVault makes the use case over the adding, the list this installation keeps, the runtime of the window and
// the feed of the changes.
func NewAddPluginVault(add VaultAdder, vaults vaultport.VaultList, saver vaultport.VaultSaver, runtime *Runtime, changes Changes) AddPluginVault {
	return AddPluginVault{add: add, vaults: vaults, saver: saver, runtime: runtime, changes: changes}
}

// Execute adds the folder at the absolute root. An empty name means the folder's name.
func (u AddPluginVault) Execute(ctx context.Context, root, name, managedBy string) (domain.Vault, error) {
	if managedBy != "" {
		return u.add.ExecuteManaged(root, name, managedBy)
	}
	v, isManaged, err := u.findManagedVault(root, vaultdomain.GetCaller(ctx))
	if err != nil {
		return domain.Vault{}, err
	}
	if !isManaged {
		return u.add.ExecuteManaged(root, name, "")
	}
	v.ManagedBy = ""
	if err := u.saver.Save(v); err != nil {
		return domain.Vault{}, err
	}
	u.runtime.updateVault(v, u.changes)
	return v, nil
}

func (u AddPluginVault) findManagedVault(root, pluginID string) (domain.Vault, bool, error) {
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
