// Package hostidentity reads and signs with the identity of this device through the host, and joins the restored identity the
// host keeps.
package hostidentity

import (
	"context"
	"errors"

	sdk "github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
)

// Identity is the identity of this device, asked of the host.
type Identity struct {
	client *sdk.Client
}

// New returns the identity served by the client.
func New(client *sdk.Client) *Identity { return &Identity{client: client} }

// GetPublicIdentity returns what is public of the identity, or session.ErrNoIdentity.
func (a *Identity) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	public, err := a.client.GetPublicIdentity(ctx)
	return toIdentity(public, err)
}

// GetOrCreateIdentity returns what is public of the identity, and has the host create the identity where there is none.
func (a *Identity) GetOrCreateIdentity(ctx context.Context) (session.Identity, error) {
	public, err := a.client.GetOrCreateIdentity(ctx)
	return toIdentity(public, err)
}

func toIdentity(public sdk.PublicIdentity, err error) (session.Identity, error) {
	if err != nil {
		return session.Identity{}, readError(err)
	}
	return session.Identity{
		AccountFingerprint: public.AccountFingerprint, DeviceSignKey: public.DeviceSignKey, Chain: public.Chain, IsBackedUp: public.IsBackedUp,
	}, nil
}

// SignAsDevice signs the message with the key of the device, or fails with session.ErrNoIdentity.
func (a *Identity) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	signature, err := a.client.SignAsDevice(ctx, message)
	return signature, readError(err)
}

// GetPendingRestore returns the restored identity that waits to be joined to a chain of its root.
func (a *Identity) GetPendingRestore(ctx context.Context) (session.PendingRestore, error) {
	pending, err := a.client.GetPendingRestore(ctx)
	if err != nil {
		return session.PendingRestore{}, readError(err)
	}
	return session.PendingRestore{IsPending: pending.IsPending, RootSignKey: pending.RootSignKey, DeviceSignKey: pending.DeviceSignKey}, nil
}

// SignAsRecovery signs the message with the recovery key of the restored identity.
func (a *Identity) SignAsRecovery(ctx context.Context, message []byte) ([]byte, error) {
	signature, err := a.client.SignAsRecovery(ctx, message)
	return signature, readError(err)
}

// CompleteRestore joins the restored identity to the chain, or keeps it as it is with none.
func (a *Identity) CompleteRestore(ctx context.Context, chain []byte) error {
	return readError(a.client.CompleteRestore(ctx, chain))
}

// PutAccountDeleted tells the host that the server deleted the account of the fingerprint.
func (a *Identity) PutAccountDeleted(ctx context.Context, fingerprint string) error {
	return readError(a.client.PutAccountDeleted(ctx, fingerprint))
}

func readError(err error) error {
	switch {
	case errors.Is(err, sdk.ErrNoIdentity):
		return errors.Join(session.ErrNoIdentity, err)
	case errors.Is(err, sdk.ErrNoPendingRestore):
		return errors.Join(session.ErrNoPendingRestore, err)
	case errors.Is(err, sdk.ErrInvalidChain):
		return errors.Join(session.ErrInvalidChain, err)
	case errors.Is(err, sdk.ErrKeyStore):
		return errors.Join(session.ErrKeyStore, err)
	}
	return err
}
