package identity

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"slices"
	"time"
)

// deviceSet is the set of devices a chain lists after some number of entries.
type deviceSet struct {
	root    ed25519.PublicKey
	active  []Device
	revoked []Device
	known   map[string]struct{}
	epoch   uint32
}

func newDeviceSet(root ed25519.PublicKey) deviceSet {
	return deviceSet{root: root, known: make(map[string]struct{})}
}

func (r *deviceSet) indexOf(sign ed25519.PublicKey) int {
	return slices.IndexFunc(r.active, func(d Device) bool { return bytes.Equal(d.Public.Sign, sign) })
}

func (r *deviceSet) isSigner(sign ed25519.PublicKey) bool {
	return bytes.Equal(sign, r.root) || r.indexOf(sign) >= 0
}

func (r *deviceSet) apply(entry Entry) {
	switch {
	case entry.Kind == KindAddDevice && entry.AddDevice != nil:
		r.active = append(r.active, Device{Public: DevicePublicKey{Sign: slices.Clone(entry.AddDevice.Device.Sign), Box: entry.AddDevice.Device.Box}, Name: entry.AddDevice.Name, AddedAt: entry.Time})
		r.known[string(entry.AddDevice.Device.Sign)] = struct{}{}
	case entry.Kind == KindRevokeDevice && entry.Revoke != nil:
		if i := r.indexOf(entry.Revoke.Device); i >= 0 {
			r.revoked = append(r.revoked, r.active[i])
			r.active = slices.Delete(slices.Clone(r.active), i, i+1)
		}
		r.epoch = entry.Revoke.Epoch
	case entry.Kind == KindRotateKeys && entry.Revoke != nil:
		r.epoch = entry.Revoke.Epoch
	}
}

func (r *deviceSet) verify(entry Entry, i int) error {
	switch entry.Kind {
	case KindAddDevice:
		return r.verifyAdd(entry, i)
	case KindRevokeDevice:
		return r.verifyRevoke(entry, i)
	case KindRotateKeys:
		return r.verifyRotate(entry, i)
	default:
		return fmt.Errorf("%w: entry %d has kind %d", ErrMalformed, i, entry.Kind)
	}
}

func (r *deviceSet) verifyAdd(entry Entry, i int) error {
	if entry.AddDevice == nil {
		return fmt.Errorf("%w: entry %d has no device", ErrMalformed, i)
	}
	if err := checkDeviceName(entry.AddDevice.Name); err != nil {
		return err
	}
	if len(entry.AddDevice.Device.Sign) != ed25519.PublicKeySize {
		return fmt.Errorf("%w: entry %d has a device signing key of %d bytes", ErrMalformed, i, len(entry.AddDevice.Device.Sign))
	}
	if err := checkBoxPublicKey(entry.AddDevice.Device.Box); err != nil {
		return fmt.Errorf("entry %d: %w", i, err)
	}
	added := entry.AddDevice.Device.Sign
	if _, ok := r.known[string(added)]; ok || bytes.Equal(added, r.root) {
		return fmt.Errorf("%w: entry %d", ErrDuplicateDevice, i)
	}
	if len(r.active) >= MaxActiveDevices {
		return fmt.Errorf("%w: entry %d", ErrTooManyDevices, i)
	}
	return nil
}

func (r *deviceSet) verifyRevoke(entry Entry, i int) error {
	revoke := entry.Revoke
	if revoke == nil {
		return fmt.Errorf("%w: entry %d has no revoke", ErrMalformed, i)
	}
	if bytes.Equal(revoke.Device, entry.Signer) {
		return fmt.Errorf("%w: entry %d", ErrSelfRevoke, i)
	}
	index := r.indexOf(revoke.Device)
	if index < 0 {
		return fmt.Errorf("%w: entry %d", ErrUnknownDevice, i)
	}
	if err := checkBoundaries(revoke.Boundaries, i); err != nil {
		return err
	}
	return r.verifyKeys(revoke, slices.Delete(slices.Clone(r.active), index, index+1), i)
}

func (r *deviceSet) verifyRotate(entry Entry, i int) error {
	revoke := entry.Revoke
	if revoke == nil || len(revoke.Device) != 0 || len(revoke.Boundaries) != 0 {
		return fmt.Errorf("%w: entry %d is not a rotation", ErrMalformed, i)
	}
	if !bytes.Equal(entry.Signer, r.root) {
		return fmt.Errorf("%w: entry %d is not signed by the recovery key", ErrUnknownSigner, i)
	}
	return r.verifyKeys(revoke, r.active, i)
}

func (r *deviceSet) verifyKeys(revoke *Revoke, remaining []Device, i int) error {
	if revoke.Epoch != r.epoch+1 {
		return fmt.Errorf("%w: entry %d raises the epoch to %d", ErrBrokenLink, i, revoke.Epoch)
	}
	if len(revoke.WrappedForRecovery.sealed) != wrappedSize || len(revoke.PreviousKeys) != previousKeysSize {
		return fmt.Errorf("%w: entry %d has keys of the wrong size", ErrMalformed, i)
	}
	if len(revoke.Wrapped) != len(remaining) {
		return fmt.Errorf("%w: entry %d", ErrWrappedSet, i)
	}
	for j, wrap := range revoke.Wrapped {
		if !bytes.Equal(wrap.Device, remaining[j].Public.Sign) || len(wrap.Wrapped.sealed) != wrappedSize {
			return fmt.Errorf("%w: entry %d", ErrWrappedSet, i)
		}
	}
	return nil
}

// Roster is the devices a chain lists, replayed from its entries: the active ones, the revoked ones, and the entries that added or
// revoked them.
type Roster struct {
	chain   Chain
	devices deviceSet
}

// ListActive returns the active devices in the order they were added.
func (r Roster) ListActive() []Device { return r.devices.active }

// ListRevoked returns the revoked devices in the order they were revoked.
func (r Roster) ListRevoked() []Device { return r.devices.revoked }

// IsActive reports whether the chain lists the signing key as an active device.
func (r Roster) IsActive(sign ed25519.PublicKey) bool { return r.devices.indexOf(sign) >= 0 }

// IsKnown reports whether the key was ever added, revoked or not.
func (r Roster) IsKnown(sign ed25519.PublicKey) bool {
	_, ok := r.devices.known[string(sign)]
	return ok
}

// GetRemoval returns the key that signed the revoke of the device, a device key or the recovery key, and the time the
// signer gave it, and false where the chain does not revoke the device.
func (r Roster) GetRemoval(device ed25519.PublicKey) (by ed25519.PublicKey, at time.Time, isRemoved bool) {
	for _, entry := range r.chain.entries[min(1, len(r.chain.entries)):] {
		if entry.Kind == KindRevokeDevice && entry.Revoke != nil && bytes.Equal(entry.Revoke.Device, device) {
			return bytes.Clone(entry.Signer), entry.Time, true
		}
	}
	return nil, time.Time{}, false
}

// GetRevokedSince returns the signing keys revoked by the entries after the prefix.
func (r Roster) GetRevokedSince(prefix Chain) []ed25519.PublicKey {
	entries := r.chain.entries
	var revoked []ed25519.PublicKey
	for i := len(prefix.entries); i < len(entries); i++ {
		if entry := entries[i]; entry.Kind == KindRevokeDevice && entry.Revoke != nil {
			revoked = append(revoked, slices.Clone(entry.Revoke.Device))
		}
	}
	return revoked
}

// CoolingOff is how long a revoke signed by a device, not by the recovery key, is shown as a notice to the other devices.
const CoolingOff = 72 * time.Hour

// DeviceRevocation is a revoke of a device that another device signed. ID is the hash of the entry; At is the time the signer gave it, which the signer chose.
type DeviceRevocation struct {
	ID     [32]byte
	By     ed25519.PublicKey
	Device ed25519.PublicKey
	At     time.Time
}

// ListDeviceRevocations returns the revokes signed by a device, not by the recovery key, in the order of the chain.
func (r Roster) ListDeviceRevocations() []DeviceRevocation {
	entries := r.chain.entries
	var found []DeviceRevocation
	for i := 1; i < len(entries); i++ {
		entry := entries[i]
		if entry.Kind != KindRevokeDevice || entry.Revoke == nil || bytes.Equal(entry.Signer, r.chain.Root().Sign) {
			continue
		}
		found = append(found, DeviceRevocation{ID: entries.getHash(i), By: bytes.Clone(entry.Signer), Device: bytes.Clone(entry.Revoke.Device), At: entry.Time})
	}
	return found
}

// DeviceAddition is the addition of a device that another device signed. ID is the hash of the entry; At is the time the signer gave it, which the signer chose.
type DeviceAddition struct {
	ID     [32]byte
	By     ed25519.PublicKey
	Device ed25519.PublicKey
	At     time.Time
}

// ListDeviceAdditions returns the additions signed by a device, not by the recovery key, in the order of the chain.
func (r Roster) ListDeviceAdditions() []DeviceAddition {
	entries := r.chain.entries
	var found []DeviceAddition
	for i := 1; i < len(entries); i++ {
		entry := entries[i]
		if entry.Kind != KindAddDevice || entry.AddDevice == nil || bytes.Equal(entry.Signer, r.chain.Root().Sign) {
			continue
		}
		found = append(found, DeviceAddition{ID: entries.getHash(i), By: bytes.Clone(entry.Signer), Device: bytes.Clone(entry.AddDevice.Device.Sign), At: entry.Time})
	}
	return found
}
