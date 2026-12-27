package windowsession

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// VaultUpdates brings a change to the list of vaults into the window, which keeps a copy of the vault it opened.
type VaultUpdates struct {
	runtime *Runtime
	changes Changes
}

// NewVaultUpdates makes the updates over the runtime of the window and the feed of the changes its views read.
func NewVaultUpdates(runtime *Runtime, changes Changes) VaultUpdates {
	return VaultUpdates{runtime: runtime, changes: changes}
}

// UpdateVault replaces the copy of the vault v and publishes a reload, so the views read the vault again. A window that
// has another vault open stays as it is.
func (u VaultUpdates) UpdateVault(v domain.Vault) {
	u.runtime.vaultMu.Lock()
	defer u.runtime.vaultMu.Unlock()
	if u.runtime.GetCurrentVault().ID != v.ID {
		return
	}
	u.runtime.vault.Store(&v)
	u.changes.Publish(window.Change{ShouldReload: true})
}
