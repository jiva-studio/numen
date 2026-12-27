package vault

import (
	"context"

	vaultdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/vault"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// ShownVault receives a change to the list, since a window keeps a copy of the vault it opened.
type ShownVault interface {
	// UpdateVault replaces what the window knows of the vault v. A window that shows another vault stays as it is.
	UpdateVault(v domain.Vault)
}

// AddPluginVault adds a folder to the list on behalf of a plugin. The folder of a vault the calling plugin manages, added
// without a manager, becomes an ordinary vault, which anyone may write: it stays on the list under its name, and a window
// that shows it goes on showing it.
type AddPluginVault struct {
	add   Add
	shown ShownVault
}

// NewAddPluginVault makes the use case over Add and the vault of the window the plugin works for.
func NewAddPluginVault(add Add, shown ShownVault) AddPluginVault {
	return AddPluginVault{add: add, shown: shown}
}

// Execute adds the folder at the absolute root. An empty name means the folder's name. A managedBy that is not empty makes
// the vault one that only the plugin with that id writes.
func (u AddPluginVault) Execute(ctx context.Context, root, name, managedBy string) (domain.Vault, error) {
	if managedBy != "" {
		return u.add.ExecuteManaged(root, name, managedBy)
	}
	v, isManaged, err := u.findManagedVault(root, vaultdomain.GetCaller(ctx))
	if err != nil {
		return domain.Vault{}, err
	}
	if !isManaged {
		return u.add.Execute(root, name)
	}
	v.ManagedBy = ""
	if err := u.add.saver.Save(v); err != nil {
		return domain.Vault{}, err
	}
	u.shown.UpdateVault(v)
	return v, nil
}

func (u AddPluginVault) findManagedVault(root, pluginID string) (domain.Vault, bool, error) {
	if pluginID == "" {
		return domain.Vault{}, false, nil
	}
	listed, err := u.add.vaults.List()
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
