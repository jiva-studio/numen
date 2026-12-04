package identity

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"maps"
	"slices"
	"time"
)

const (
	labelKeyHistory  = "numen/v1/key-history"
	previousKeysSize = sealNonceSize + plainSize + 16
)

// Revoke is the entry that removes a device and moves the account to the next epoch of keys. The revoke of a device records in
// Boundaries the head of each log that held an entry of the device when it was signed; a rotation records none.
type Revoke struct {
	Device             ed25519.PublicKey
	Epoch              uint32
	AccountBox         [32]byte
	WrappedForRecovery WrappedAccountKeys
	PreviousKeys       []byte
	Wrapped            []DeviceWrap
	Boundaries         []LogPosition
}

// DeviceWrap holds the keys of an epoch wrapped for one device.
type DeviceWrap struct {
	Device  ed25519.PublicKey
	Wrapped WrappedAccountKeys
}

// RevokeDevice returns a chain that revokes the device and the keys of the next epoch; the receiver is not changed.
// The current keys are sealed under the new key encryption key, so the chain keeps the history of the keys. The revoke records a
// RevokeDevice returns a chain that revokes the device and the keys of the next epoch; the receiver is not changed.
// The current keys are sealed under the new key encryption key, so the chain keeps the history of the keys. The revoke records a
// sorted copy of the boundaries.
func (c Chain) RevokeDevice(by Signer, current AccountKeys, device ed25519.PublicKey, boundaries []LogPosition, random io.Reader, at time.Time) (Chain, AccountKeys, error) {
	if len(c.entries) == 0 {
		return Chain{}, AccountKeys{}, fmt.Errorf("%w: the chain has no genesis", ErrMalformed)
	}
	var remaining []Device
	for _, one := range c.GetRoster().ListActive() {
		if !bytes.Equal(one.Public.Sign, device) {
			remaining = append(remaining, one)
		}
	}
	revoke, fresh, err := c.GetKeyHistory().makeNextEpoch(current, remaining, random)
	if err != nil {
		return Chain{}, AccountKeys{}, err
	}
	revoke.Device = slices.Clone(device)
	revoke.Boundaries = sortPositions(boundaries)
	return c.appendKeys(by, KindRevokeDevice, revoke, current, fresh, at)
}

// RotateKeys returns a chain that starts the next epoch of keys for every active device and removes none. Only the recovery key signs it:
// a restore from the words rotates, so the keys a chain wrapped for the recovery key are never the keys in use.
func (c Chain) RotateKeys(by RecoveryKey, current AccountKeys, random io.Reader, at time.Time) (Chain, AccountKeys, error) {
	if len(c.entries) == 0 {
		return Chain{}, AccountKeys{}, fmt.Errorf("%w: the chain has no genesis", ErrMalformed)
	}
	revoke, fresh, err := c.GetKeyHistory().makeNextEpoch(current, c.GetRoster().ListActive(), random)
	if err != nil {
		return Chain{}, AccountKeys{}, err
	}
	return c.appendKeys(by, KindRotateKeys, revoke, current, fresh, at)
}

func (c Chain) appendKeys(by Signer, kind EntryKind, revoke *Revoke, current, fresh AccountKeys, at time.Time) (Chain, AccountKeys, error) {
	next := Chain{entries: c.entries.appendSigned(by, Entry{Kind: kind, Revoke: revoke}, at)}
	if err := next.Verify(); err != nil {
		return Chain{}, AccountKeys{}, err
	}
	fresh.epoch = revoke.Epoch
	fresh.earlier = maps.Clone(current.earlier)
	if fresh.earlier == nil {
		fresh.earlier = make(map[uint32][32]byte)
	}
	fresh.earlier[revoke.Epoch-1] = current.kek
	fresh.earlierBox = maps.Clone(current.earlierBox)
	if fresh.earlierBox == nil {
		fresh.earlierBox = make(map[uint32][32]byte)
	}
	fresh.earlierBox[revoke.Epoch-1] = current.box
	return next, fresh, nil
}

func newHistoryAEAD(kek [32]byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, kek[:], nil, labelKeyHistory, sealKeySize)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func getHistoryAssociatedData(epoch uint32) []byte {
	return binary.BigEndian.AppendUint32([]byte(labelKeyHistory), epoch)
}

func sealPreviousKeys(random io.Reader, fresh AccountKeys, epoch uint32, previous AccountKeys) ([]byte, error) {
	aead, err := newHistoryAEAD(fresh.kek)
	if err != nil {
		return nil, fmt.Errorf("identity: derive key history key: %w", err)
	}
	nonce := make([]byte, sealNonceSize)
	if _, err := io.ReadFull(random, nonce); err != nil {
		return nil, fmt.Errorf("identity: read key history nonce: %w", err)
	}
	plain := append(slices.Clone(previous.box[:]), previous.kek[:]...)
	defer clear(plain)
	return aead.Seal(nonce, nonce, plain, getHistoryAssociatedData(epoch)), nil
}

func openPreviousKeys(kek [32]byte, epoch uint32, sealed []byte) (box, previous [32]byte, err error) {
	aead, err := newHistoryAEAD(kek)
	if err != nil || len(sealed) != previousKeysSize {
		return [32]byte{}, [32]byte{}, ErrUnwrap
	}
	plain, err := aead.Open(nil, sealed[:sealNonceSize], sealed[sealNonceSize:], getHistoryAssociatedData(epoch))
	if err != nil || len(plain) != plainSize {
		return [32]byte{}, [32]byte{}, ErrUnwrap
	}
	defer clear(plain)
	return [32]byte(plain[:32]), [32]byte(plain[32:]), nil
}

func (r *Revoke) getWrapFor(sign ed25519.PublicKey) (WrappedAccountKeys, bool) {
	for _, wrap := range r.Wrapped {
		if bytes.Equal(wrap.Device, sign) {
			return wrap.Wrapped, true
		}
	}
	return WrappedAccountKeys{}, false
}

// Epoch returns the epoch of the keys; 0 for keys that were just unwrapped, until KeyHistory.Open sets it.
func (a AccountKeys) Epoch() uint32 { return a.epoch }
