// Package unlink ends the sync of a vault on this device and leaves its files where they are.
package unlink

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Deps are what the use cases need. Errors is optional: without it no error the sync raised is cleared.
type Deps struct {
	Links  ports.Links
	Forget ports.Forgetter
	Vaults VaultList
	Cloud  CloudDeleter
	Locker ports.VaultLocker
	Errors VaultErrors
}

// VaultList changes which vaults the application shows and who may write them.
type VaultList interface {
	// GetVault returns the vault the window shows, and host.ErrNoVault when it shows none.
	GetVault(ctx context.Context) (domain.Vault, error)
	GetVaults(ctx context.Context) ([]domain.Vault, error)
	// AddVault adds the folder as a vault anyone may write, also when this plugin manages the vault in it.
	AddVault(ctx context.Context, path, name string) (domain.Vault, error)
	RemoveVault(ctx context.Context, id domain.VaultID) (string, error)
}

// VaultErrors clears the errors the sync raised for a vault, so a vault that no longer syncs does not stop the sync of the device.
type VaultErrors interface {
	ClearVault(ctx context.Context, id domain.VaultID) error
}

// CloudDeleter deletes a synced vault from the cloud and forgets the links of this device to it. The caller holds the lock of held.
type CloudDeleter interface {
	ExecuteHeld(ctx context.Context, remoteID string, held domain.VaultID) error
}

// StopSync ends the sync of a vault of this account on this device.
type StopSync struct{ deps Deps }

// NewStopSync returns the use case over the dependencies.
func NewStopSync(deps Deps) *StopSync { return &StopSync{deps: deps} }

// Execute forgets the link and what the sync kept of the vault, so the vault is not synced any more. The files stay, and
// so does the synced vault on the server, unless isDeleting is set: then the cloud copy is deleted first, and the vault
// stays linked when that fails.
func (u *StopSync) Execute(ctx context.Context, id domain.VaultID, isDeleting bool) error {
	unlock, err := u.deps.Locker.CancelAndLock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	link, err := u.deps.Links.ReadLink(ctx, id)
	if errors.Is(err, vaultlink.ErrNotConnected) {
		return domainshare.ErrNotConnected
	}
	if err != nil {
		return err
	}
	if link.Kind == vaultlink.KindReceived {
		return domainshare.ErrReceivedStop
	}
	if isDeleting {
		err = u.deps.Cloud.ExecuteHeld(ctx, link.RemoteVaultID, id)
	} else {
		err = u.deps.Forget.ForgetVault(ctx, id)
	}
	if err != nil {
		return err
	}
	return clearVaultErrors(ctx, u.deps.Errors, id)
}

func clearVaultErrors(ctx context.Context, errs VaultErrors, id domain.VaultID) error {
	if errs == nil {
		return nil
	}
	return errs.ClearVault(ctx, id)
}

// Leave drops a share another person made with this account.
type Leave struct{ deps Deps }

// NewLeave returns the use case over the dependencies.
func NewLeave(deps Deps) *Leave { return &Leave{deps: deps} }

// Execute forgets the link and makes the folder of the share an ordinary folder. Its vault goes off the list of the
// installation. The vault the window shows and the only vault stay on the list as vaults anyone may write, since the
// application removes neither. The files stay. The owner is not told: the share log has no entry a reader may sign, so
// the owner goes on listing this account as a reader until it removes it.
func (u *Leave) Execute(ctx context.Context, id domain.VaultID) error {
	unlock, err := u.deps.Locker.CancelAndLock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	link, err := u.deps.Links.ReadLink(ctx, id)
	if err != nil && !errors.Is(err, vaultlink.ErrNotConnected) {
		return err
	}
	if err != nil || link.Kind != vaultlink.KindReceived {
		return domainshare.ErrNotReceived
	}
	if err := u.leave(ctx, id, link); err != nil {
		return errors.Join(domainshare.ErrNotLeft, err)
	}
	return clearVaultErrors(ctx, u.deps.Errors, id)
}

func (u *Leave) leave(ctx context.Context, id domain.VaultID, link vaultlink.Link) error {
	listed, isStaying, err := u.findStayingVault(ctx, id)
	if err != nil {
		return err
	}
	if isStaying {
		// The list changes first: a list that cannot be saved leaves the share as it was.
		if _, err := u.deps.Vaults.AddVault(ctx, listed.Path, listed.Name); err != nil {
			return err
		}
		return u.deps.Forget.ForgetVault(ctx, id)
	}
	// The store folder of a vault is reached only while the vault is on the list.
	if err := u.deps.Forget.ForgetVault(ctx, id); err != nil {
		return err
	}
	if _, err := u.deps.Vaults.RemoveVault(ctx, id); err != nil {
		link.ServerSeq = 0
		return errors.Join(err, u.deps.Links.WriteLink(ctx, id, link))
	}
	return nil
}

func (u *Leave) findStayingVault(ctx context.Context, id domain.VaultID) (domain.Vault, bool, error) {
	listed, err := u.deps.Vaults.GetVaults(ctx)
	if err != nil {
		return domain.Vault{}, false, err
	}
	shown, err := u.deps.Vaults.GetVault(ctx)
	if err != nil && !errors.Is(err, host.ErrNoVault) {
		return domain.Vault{}, false, err
	}
	i := slices.IndexFunc(listed, func(one domain.Vault) bool { return one.ID == id })
	if i < 0 || (shown.ID != id && len(listed) > 1) {
		return domain.Vault{}, false, nil
	}
	return listed[i], true, nil
}
