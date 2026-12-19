// Package account reads and signs with the identity of this device through the host.
package account

import (
	"context"
	"errors"

	sdk "github.com/jiva-studio/numen/libs/plugin/sdk-go/account"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
)

// Account is the identity of this device, asked of the host.
type Account struct {
	client *sdk.Client
}

// New returns the identity served by the client.
func New(client *sdk.Client) *Account { return &Account{client: client} }

// GetPublicIdentity returns the account, the key and the chain of the device, or session.ErrNoIdentity.
func (a *Account) GetPublicIdentity(ctx context.Context) (session.Identity, error) {
	public, err := a.client.GetPublicIdentity(ctx)
	if err != nil {
		return session.Identity{}, readError(err)
	}
	return toIdentity(public), nil
}

// GetOrCreateIdentity returns the account, the key and the chain of the device, which the host creates where there is
// none.
func (a *Account) GetOrCreateIdentity(ctx context.Context) (session.Identity, error) {
	public, err := a.client.GetOrCreateIdentity(ctx)
	if err != nil {
		return session.Identity{}, readError(err)
	}
	return toIdentity(public), nil
}

// SignAsDevice signs the message with the key of the device under the id of this plugin, or fails with
// session.ErrNoIdentity.
func (a *Account) SignAsDevice(ctx context.Context, message []byte) ([]byte, error) {
	signature, err := a.client.SignAsDevice(ctx, message)
	return signature, readError(err)
}

func toIdentity(public sdk.PublicIdentity) session.Identity {
	return session.Identity{AccountFingerprint: public.AccountFingerprint, DeviceSignKey: public.DeviceSignKey, Chain: public.Chain}
}

func readError(err error) error {
	if errors.Is(err, sdk.ErrNoIdentity) {
		return errors.Join(session.ErrNoIdentity, err)
	}
	return err
}
