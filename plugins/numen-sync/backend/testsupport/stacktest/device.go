package stacktest

import (
	"context"
	"crypto/rand"
	"fmt"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// Device is one device of an account with the keys of libs/shared/identity. It signs, seals and opens as the core does for Numen Sync, and holds the
// chain the test gives it.
type Device struct {
	state identity.State
}

// NewDevice returns the only device of a new account.
func NewDevice(t *testing.T) *Device {
	t.Helper()
	words, err := identity.ParseRecoveryWords(NewWords(t))
	if err != nil {
		t.Fatal(err)
	}
	recovery, err := words.DeriveRecoveryKey()
	if err != nil {
		t.Fatal(err)
	}
	keys, err := identity.NewAccountKeys(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	device, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := identity.NewChain(recovery, keys, GetNow())
	if err != nil {
		t.Fatal(err)
	}
	chain, err = chain.AppendDevice(recovery, device.Public(), "Test device", GetNow())
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := keys.WrapForDevice(device.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: device, Wrapped: wrapped, Words: nil}, chain)
	if err != nil {
		t.Fatal(err)
	}
	return &Device{state: state}
}

func (d *Device) GetPublicIdentity(context.Context) (session.Identity, error) {
	return session.Identity{
		AccountFingerprint: d.state.Chain.Root().Fingerprint().String(), DeviceSignKey: d.state.Record.Device.SignerKey(), Chain: d.state.Chain.Bytes(),
		KeyEpoch: d.state.KeyEpoch(), ChainLength: checkedint.ClampUint32(d.state.Chain.Len()), IsRevoked: d.state.Status == identity.StatusRevoked, IsBackedUp: true,
	}, nil
}

func (d *Device) SignAsDevice(_ context.Context, message []byte) ([]byte, error) {
	return d.SignForPlugin(accountprotocol.SignInPluginID, message)
}

// SignForPlugin signs the message as the core signs it for the plugin of the id, such as Numen Account.
func (d *Device) SignForPlugin(pluginID string, message []byte) ([]byte, error) {
	signature := d.state.Record.Device.SignForPlugin(pluginID, message)
	return signature[:], nil
}

func (d *Device) SealData(_ context.Context, dataContext, plain []byte) ([]byte, error) {
	keys, err := d.state.OpenAccountKeys()
	if err != nil {
		return nil, err
	}
	return keys.SealForPlugin(rand.Reader, accountprotocol.SignInPluginID, dataContext, plain)
}

func (d *Device) OpenData(_ context.Context, dataContext, sealed []byte) ([]byte, error) {
	keys, err := d.state.OpenAccountKeys()
	if err != nil {
		return nil, err
	}
	plain, err := keys.OpenForPlugin(accountprotocol.SignInPluginID, dataContext, sealed)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", session.ErrCannotOpen, err)
	}
	return plain, nil
}
