package identity

import (
	"bytes"
	"crypto/ed25519"
	"fmt"
	"io"
)

// KeyHistory is the account keys a chain records across its epochs: the account box of each epoch, the keys wrapped for the
// recovery key and for each device, and the keys of each epoch sealed under the keys of the next.
type KeyHistory struct{ chain Chain }

// AccountBoxKey returns the account box public key of the latest epoch.
func (k KeyHistory) AccountBoxKey() [32]byte {
	if revoke := k.latestRevoke(); revoke != nil {
		return revoke.AccountBox
	}
	entries := k.chain.entries
	if len(entries) == 0 || entries[0].Genesis == nil {
		return [32]byte{}
	}
	return entries[0].Genesis.AccountBox
}

// HasAccountBoxKey reports whether the box is the account box public key of one of the epochs of the chain.
func (k KeyHistory) HasAccountBoxKey(box [32]byte) bool {
	entries := k.chain.entries
	if len(entries) == 0 || entries[0].Genesis == nil {
		return false
	}
	if entries[0].Genesis.AccountBox == box {
		return true
	}
	for i := 1; i < len(entries); i++ {
		if revoke := entries.getKeyChange(i); revoke != nil && revoke.AccountBox == box {
			return true
		}
	}
	return false
}

// WrappedForRecovery returns the account keys of the latest epoch wrapped for the recovery key.
func (k KeyHistory) WrappedForRecovery() WrappedAccountKeys {
	if revoke := k.latestRevoke(); revoke != nil {
		return revoke.WrappedForRecovery
	}
	entries := k.chain.entries
	if len(entries) == 0 || entries[0].Genesis == nil {
		return WrappedAccountKeys{}
	}
	return entries[0].Genesis.WrappedForRecovery
}

func (k KeyHistory) latestRevoke() *Revoke {
	for i := len(k.chain.entries) - 1; i > 0; i-- {
		if revoke := k.chain.entries.getKeyChange(i); revoke != nil {
			return revoke
		}
	}
	return nil
}

// Epoch returns the number of key changes in the chain, revokes and rotations: 0 until the first one.
func (k KeyHistory) Epoch() uint32 {
	if revoke := k.latestRevoke(); revoke != nil {
		return revoke.Epoch
	}
	return 0
}

// GetWrappedFor returns the keys wrapped for the device by the latest entry that wraps for it; the genesis is not looked at.
func (k KeyHistory) GetWrappedFor(device ed25519.PublicKey) (WrappedAccountKeys, bool) {
	for i := len(k.chain.entries) - 1; i > 0; i-- {
		revoke := k.chain.entries.getKeyChange(i)
		if revoke == nil {
			continue
		}
		if wrapped, ok := revoke.getWrapFor(device); ok {
			return wrapped, true
		}
	}
	return WrappedAccountKeys{}, false
}

// Open returns the keys of the latest epoch with the key encryption key of every earlier epoch.
// The keys must be the ones of the latest epoch, or the error is ErrUnwrap.
func (k KeyHistory) Open(current AccountKeys) (AccountKeys, error) {
	if current.BoxPublicKey() != k.AccountBoxKey() {
		return AccountKeys{}, fmt.Errorf("%w: the keys are not those of the latest epoch", ErrUnwrap)
	}
	return k.openFrom(current, k.Epoch())
}

func (k KeyHistory) openFrom(current AccountKeys, epoch uint32) (AccountKeys, error) {
	keys := current
	keys.epoch = epoch
	keys.earlier = make(map[uint32][32]byte)
	keys.earlierBox = make(map[uint32][32]byte)
	kek := current.kek
	for i := len(k.chain.entries) - 1; i > 0; i-- {
		revoke := k.chain.entries.getKeyChange(i)
		if revoke == nil || revoke.Epoch > epoch {
			continue
		}
		box, previous, err := openPreviousKeys(kek, revoke.Epoch, revoke.PreviousKeys)
		if err != nil {
			return AccountKeys{}, err
		}
		if public, err := deriveBoxPublicKey(box); err != nil || public != k.getAccountBox(revoke.Epoch-1) {
			return AccountKeys{}, fmt.Errorf("%w: the key history of epoch %d holds another account box", ErrUnwrap, revoke.Epoch)
		}
		keys.earlier[revoke.Epoch-1] = previous
		keys.earlierBox[revoke.Epoch-1] = box
		kek = previous
	}
	return keys, nil
}

func (k KeyHistory) getAccountBox(epoch uint32) [32]byte {
	entries := k.chain.entries
	for i := 1; i < len(entries); i++ {
		if revoke := entries.getKeyChange(i); revoke != nil && revoke.Epoch == epoch {
			return revoke.AccountBox
		}
	}
	if len(entries) == 0 || entries[0].Genesis == nil || epoch != 0 {
		return [32]byte{}
	}
	return entries[0].Genesis.AccountBox
}

// getKeyEpoch returns the epoch of the keys the chain last gave the device: the epoch it was added in or the epoch of the
// last key change that wrapped keys for it, up to its revoke.
func (k KeyHistory) getKeyEpoch(sign ed25519.PublicKey) uint32 {
	entries := k.chain.entries
	var epoch, held uint32
	for i := 1; i < len(entries); i++ {
		entry, revoke := entries[i], entries.getKeyChange(i)
		switch {
		case entry.Kind == KindAddDevice && entry.AddDevice != nil && bytes.Equal(entry.AddDevice.Device.Sign, sign):
			held = epoch
		case revoke != nil:
			if bytes.Equal(revoke.Device, sign) {
				return held
			}
			epoch = revoke.Epoch
			if _, ok := revoke.getWrapFor(sign); ok {
				held = epoch
			}
		}
	}
	return held
}

// getKeyIndex returns the index of the last entry that gave the device keys, by adding it or by wrapping keys for it; -1 for none.
func (k KeyHistory) getKeyIndex(sign ed25519.PublicKey) int {
	entries := k.chain.entries
	found := -1
	for i := 1; i < len(entries); i++ {
		entry := entries[i]
		if entry.Kind == KindAddDevice && entry.AddDevice != nil && bytes.Equal(entry.AddDevice.Device.Sign, sign) {
			found = i
		}
		if (entry.Kind == KindRevokeDevice || entry.Kind == KindRotateKeys) && entry.Revoke != nil {
			if _, ok := entry.Revoke.getWrapFor(sign); ok {
				found = i
			}
		}
	}
	return found
}

// makeNextEpoch makes the account keys of the next epoch and the key change that records them: wrapped for the recovery key and
// for each remaining device, with the current keys sealed under them.
func (k KeyHistory) makeNextEpoch(current AccountKeys, remaining []Device, random io.Reader) (*Revoke, AccountKeys, error) {
	fresh, err := NewAccountKeys(random)
	if err != nil {
		return nil, AccountKeys{}, err
	}
	epoch := k.Epoch() + 1
	forRecovery, err := fresh.WrapForRecovery(k.chain.Root())
	if err != nil {
		return nil, AccountKeys{}, err
	}
	previous, err := sealPreviousKeys(random, fresh, epoch, current)
	if err != nil {
		return nil, AccountKeys{}, err
	}
	var wraps []DeviceWrap
	for _, one := range remaining {
		wrapped, err := fresh.WrapForDevice(one.Public)
		if err != nil {
			return nil, AccountKeys{}, err
		}
		wraps = append(wraps, DeviceWrap{Device: one.Public.Sign, Wrapped: wrapped})
	}
	return &Revoke{
		Epoch:              epoch,
		AccountBox:         fresh.BoxPublicKey(),
		WrappedForRecovery: forRecovery,
		PreviousKeys:       previous,
		Wrapped:            wraps,
	}, fresh, nil
}
