package unlink

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// UnsentChanges reports whether a vault has changes that did not reach the server. The caller holds the lock of the vault.
type UnsentChanges interface {
	HasUnsent(ctx context.Context, id domain.VaultID) (bool, error)
}

// DisconnectDeps are what Disconnect needs. Errors is optional: without it no error the sync raised is cleared.
type DisconnectDeps struct {
	Links  ports.Links
	Forget ports.Forgetter
	Locker ports.VaultLocker
	Unsent UnsentChanges
	Errors VaultErrors
}

// Disconnect ends the sync of a vault of this account on this device when the synced vault on the server already holds
// every note of it, so the files of the vault may go. It sends nothing and changes nothing on the server.
type Disconnect struct{ deps DisconnectDeps }

// NewDisconnect returns the use case over the dependencies.
func NewDisconnect(deps DisconnectDeps) *Disconnect { return &Disconnect{deps: deps} }

// Execute forgets the link and what the sync kept of the vault. A vault that is not connected, a vault shared with this
// account and a vault with a change that did not reach the server refuse it, and the vault stays connected.
func (u *Disconnect) Execute(ctx context.Context, id domain.VaultID) error {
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
	isUnsent, err := u.deps.Unsent.HasUnsent(ctx, id)
	if err != nil {
		return err
	}
	if isUnsent {
		return vaultlink.ErrUnsent
	}
	if err := u.deps.Forget.ForgetVault(ctx, id); err != nil {
		return err
	}
	return clearVaultErrors(ctx, u.deps.Errors, id)
}
