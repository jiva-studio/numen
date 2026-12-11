// Package unlink ends the sync of a vault on this device and leaves its files where they are.
package unlink

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Deps are what the use cases need. Errors is optional: without it no error the sync raised is cleared.
type Deps struct {
	Links  ports.Links
	Forget ports.Forgetter
	Vaults ports.VaultList
	Cloud  CloudDeleter
	Locker ports.VaultLocker
	Errors VaultErrors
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

// Execute forgets the link and takes the vault of the share off the list of the installation, which makes its folder
// an ordinary folder. The files stay. The owner is not told: the share log has no entry a reader may sign, so the owner
// goes on listing this account as a reader until it removes it.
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
	if err := u.deps.Forget.ForgetVault(ctx, id); err != nil {
		return err
	}
	if _, err := u.deps.Vaults.RemoveVault(ctx, id); err != nil {
		link.ServerSeq = 0
		return errors.Join(err, u.deps.Links.WriteLink(ctx, id, link))
	}
	return clearVaultErrors(ctx, u.deps.Errors, id)
}
