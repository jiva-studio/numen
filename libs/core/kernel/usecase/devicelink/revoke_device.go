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

// Execute makes the chain that revokes the device with the fingerprint and the keys of the next epoch, and keeps them in memory until the
// server accepted the chain, in place of an earlier pending revoke; it forgets why an earlier revoke of the device failed. It never revokes
// this device (ErrOwnDevice) and never leaves the account with no device (ErrLastDevice); a device that is not active is ErrUnknownDevice.
func (u *RevokeDevice) Execute(ctx context.Context, fingerprint string) error {
	state, err := u.revocation.record.ReadState(ctx)
	if err != nil {
		return err
	}
	if state.Status == identitylib.StatusRevoked {
		return identitydomain.ErrDeviceRevoked
	}
	target, err := findActiveDevice(state.Chain, state.Record.Device.SignerKey(), fingerprint)
	if err != nil {
		return err
	}
	chain, err := u.revocation.makeChain(state, target)
	if err != nil {
		return mapDeviceError(err)
	}
	store, release := u.revokes.hold()
	defer release()
	delete(store.failures, string(target))
	store.revoke = &pendingRevoke{chain: chain, device: target}
	store.notifyLocked()
	return nil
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
