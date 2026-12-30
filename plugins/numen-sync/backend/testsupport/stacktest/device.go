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
	recovery identity.RecoveryKey
	state    identity.State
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
	return newDevice(t, recovery)
}

func newDevice(t *testing.T, recovery identity.RecoveryKey) *Device {
	t.Helper()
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
	return &Device{recovery: recovery, state: state}
}

// AddDevice returns a second device of the account, with the chain that has both, which this device holds from now on too.
func (d *Device) AddDevice(t *testing.T) *Device {
	t.Helper()
	added, err := identity.NewDeviceKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := d.state.Chain.AppendDevice(d.recovery, added.Public(), "Second device", GetNow())
	if err != nil {
		t.Fatal(err)
	}
	wrapped, err := d.openAccountKeys(t).WrapForDevice(added.Public())
	if err != nil {
		t.Fatal(err)
	}
	state, err := identity.NewState(identity.Record{Device: added, Wrapped: wrapped, Words: nil}, chain)
	if err != nil {
		t.Fatal(err)
	}
	d.AdoptChain(t, chain)
	return &Device{recovery: d.recovery, state: state}
}

// RestoreDevice returns a device restored from the recovery words of the account. It holds a chain and keys of its own until join
// gives it the chain of this device with the restored device in it and the keys of a new epoch.
func (d *Device) RestoreDevice(t *testing.T) (restored *Device, join func()) {
	t.Helper()
	restored = newDevice(t, d.recovery)
	return restored, func() {
		t.Helper()
		added := restored.state.Record.Device
		chain, err := d.state.Chain.AppendDevice(d.recovery, added.Public(), "Restored device", GetNow())
		if err != nil {
			t.Fatal(err)
		}
		chain, _, err = chain.RotateKeys(d.recovery, d.openAccountKeys(t), rand.Reader, GetNow())
		if err != nil {
			t.Fatal(err)
		}
		wrapped, isAdded := chain.GetKeyHistory().GetWrappedFor(added.SignerKey())
		if !isAdded {
			t.Fatal("the new epoch has no keys for the restored device")
		}
		if restored.state, err = identity.NewState(identity.Record{Device: added, Wrapped: wrapped, Words: nil}, chain); err != nil {
			t.Fatal(err)
		}
	}
}

// GetIdentity returns what this device holds now: its record and its chain.
func (d *Device) GetIdentity() (identity.Record, identity.Chain) {
	return d.state.Record, d.state.Chain
}

// RevokeDevice returns the chain that revokes the other device of the account with the boundaries of its logs. This device holds its own chain until AdoptChain.
func (d *Device) RevokeDevice(t *testing.T, other *Device, boundaries ...identity.LogPosition) identity.Chain {
	t.Helper()
	chain, _, err := d.state.Chain.RevokeDevice(d.recovery, d.openAccountKeys(t), other.state.Record.Device.SignerKey(), boundaries, rand.Reader, GetNow())
	if err != nil {
		t.Fatal(err)
	}
	return chain
}

func (d *Device) AdoptChain(t *testing.T, chain identity.Chain) {
	t.Helper()
	state, err := d.state.Adopt(chain)
	if err != nil {
		t.Fatal(err)
	}
	d.state = state
}

func (d *Device) openAccountKeys(t *testing.T) identity.AccountKeys {
	t.Helper()
	keys, err := d.state.OpenAccountKeys()
	if err != nil {
		t.Fatal(err)
	}
	return keys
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

// OpenBox opens a box sealed to the account of this device, as the core opens it for Numen Sync.
func (d *Device) OpenBox(_ context.Context, boxContext, sealed []byte) ([]byte, error) {
	keys, err := d.state.OpenAccountKeys()
	if err != nil {
		return nil, err
	}
	return keys.OpenSealedBox(accountprotocol.SignInPluginID, boxContext, sealed)
}
