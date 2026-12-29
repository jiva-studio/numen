package devicelink

import (
	"bytes"
	"context"
	"fmt"

	identitydomain "github.com/jiva-studio/numen/libs/core/kernel/domain/identity"
	identitylib "github.com/jiva-studio/numen/libs/shared/identity"
)

// RevokeDevice removes a device from the account.
type RevokeDevice struct {
	revokes    revokeHold
	revocation revocation
}

// NewRevokeDevice returns the use case that revokes a device.
func NewRevokeDevice(d Deps) *RevokeDevice {
	return &RevokeDevice{revokes: d.revokes, revocation: d.getRevocation()}
}

// Execute signs the chain that revokes the device with the fingerprint and the keys of the next epoch, and keeps the removal of the
// device beside the identity, behind the earlier ones, until a chain the server holds revokes it; it forgets why an earlier revoke of
// the device failed. It never revokes this device (ErrOwnDevice) and never leaves the account with no device (ErrLastDevice); a device
// that is not active is ErrUnknownDevice. A removal the key store refuses to keep is not started (ErrKeyStore).
func (u *RevokeDevice) Execute(ctx context.Context, fingerprint string) error {
	state, err := u.revocation.record.ReadState(ctx)
	if err != nil {
		return err
	}
	if state.Status == identitylib.StatusRevoked {
		return identitydomain.ErrDeviceRevoked
	}
	own := state.Record.Device.SignerKey()
	target, err := findActiveDevice(state.Chain, own, fingerprint)
	if err != nil {
		return err
	}
	revoke := &pendingRevoke{device: target}
	if err := u.revocation.signLocked(state, revoke, nil); err != nil {
		return mapDeviceError(err)
	}
	store, release := u.revokes.hold(ctx)
	defer release()
	store.settleLocked(state)
	store.removals.owner = own
	return store.addRevokeLocked(ctx, revoke)
}

func findActiveDevice(chain identitylib.Chain, own []byte, fingerprint string) ([]byte, error) {
	active := chain.GetRoster().ListActive()
	if len(active) <= 1 {
		return nil, identitydomain.ErrLastDevice
	}
	for _, device := range active {
		if device.Public.Fingerprint().String() != fingerprint {
			continue
		}
		if bytes.Equal(device.Public.Sign, own) {
			return nil, identitydomain.ErrOwnDevice
		}
		return device.Public.Sign, nil
	}
	return nil, fmt.Errorf("%w: no active device has the fingerprint", identitydomain.ErrUnknownDevice)
}
