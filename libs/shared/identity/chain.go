package identity

import (
	"bytes"
	"crypto/ed25519"
	"encoding/binary"
	"fmt"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxDeviceName = 64

type EntryKind uint8

const (
	KindGenesis      EntryKind = 1
	KindAddDevice    EntryKind = 2
	KindRevokeDevice EntryKind = 3
	KindRotateKeys   EntryKind = 4
)

type Entry struct {
	Seq       uint64
	Prev      [32]byte
	Kind      EntryKind
	Time      time.Time
	Signer    ed25519.PublicKey
	Genesis   *Genesis
	AddDevice *AddDevice
	Revoke    *Revoke
	Signature [64]byte
}

type Genesis struct {
	Recovery           RecoveryPublicKey
	AccountBox         [32]byte
	WrappedForRecovery WrappedAccountKeys
}

type AddDevice struct {
	Device DevicePublicKey
	Name   string
}

type Device struct {
	Public  DevicePublicKey
	Name    string
	AddedAt time.Time
}

// Signer signs a chain entry. RecoveryKey and DeviceKey implement it.
type Signer interface {
	SignerKey() ed25519.PublicKey
	signEntry(message []byte) []byte
}

// Chain is a signed, append-only log of devices rooted in the recovery signing key. GetRoster reads the devices it lists and
// GetKeyHistory the account keys of its epochs.
type Chain struct{ entries entryLog }

func getEntryTime(at time.Time, last Entry) time.Time {
	at = at.UTC().Truncate(time.Second)
	if at.Before(last.Time) {
		return last.Time
	}
	return at
}

func NewChain(root RecoveryKey, account AccountKeys, at time.Time) (Chain, error) {
	public := root.Public()
	wrapped, err := account.WrapForRecovery(public)
	if err != nil {
		return Chain{}, err
	}
	entries := entryLog{{
		Kind:    KindGenesis,
		Time:    at.UTC().Truncate(time.Second),
		Signer:  slices.Clone(public.Sign),
		Genesis: &Genesis{Recovery: RecoveryPublicKey{Sign: slices.Clone(public.Sign), Box: public.Box}, AccountBox: account.BoxPublicKey(), WrappedForRecovery: wrapped},
	}}
	entries.sign(0, root)
	return Chain{entries: entries}, nil
}

func (c Chain) Len() int { return len(c.entries) }

// IsExtensionOf reports whether the first prefix.Len() entries of c equal the entries of prefix.
// An empty prefix is not a prefix of anything.
func (c Chain) IsExtensionOf(prefix Chain) bool {
	if len(prefix.entries) == 0 || len(prefix.entries) > len(c.entries) {
		return false
	}
	for i := range prefix.entries {
		if prefix.entries.getHash(i) != c.entries.getHash(i) {
			return false
		}
	}
	return true
}

// HasSameGenesis reports whether both chains start with the same entry. A restore from the recovery words starts a chain of its own,
// which shares the root with the chain of the account and no entry.
func (c Chain) HasSameGenesis(other Chain) bool {
	return len(c.entries) > 0 && len(other.entries) > 0 && c.entries.getHash(0) == other.entries.getHash(0)
}

// AppendDevice returns a new chain; the receiver is not changed.
func (c Chain) AppendDevice(by Signer, device DevicePublicKey, name string, at time.Time) (Chain, error) {
	if len(c.entries) == 0 {
		return Chain{}, fmt.Errorf("%w: the chain has no genesis", ErrMalformed)
	}
	if err := checkDeviceName(name); err != nil {
		return Chain{}, err
	}
	next := Chain{entries: c.entries.appendSigned(by, Entry{
		Kind:      KindAddDevice,
		AddDevice: &AddDevice{Device: DevicePublicKey{Sign: slices.Clone(device.Sign), Box: device.Box}, Name: name},
	}, at)}
	if err := next.Verify(); err != nil {
		return Chain{}, err
	}
	return next, nil
}

// MaxChainBytes is the longest encoded chain a device or the server accepts.
const MaxChainBytes = 192 << 10

// RecoveryReserveBytes is the last part of MaxChainBytes that only entries signed by the recovery key may fill, so a device that fills the
// chain with its own entries cannot keep the recovery key from revoking it.
const RecoveryReserveBytes = 32 << 10

// MaxActiveDevices is the most devices a chain lists as active.
const MaxActiveDevices = 32

// Verify checks, entry by entry: the kind, the link to the entry before, the signer, the signature, the rules of each kind and the size.
func (c Chain) Verify() error {
	if len(c.entries) == 0 {
		return fmt.Errorf("%w: the chain has no entries", ErrMalformed)
	}
	var state deviceSet
	for i, entry := range c.entries {
		if err := c.entries.verify(i, &state); err != nil {
			return err
		}
		if i > 0 {
			state.apply(entry)
		}
	}
	return c.checkSize()
}

func (c Chain) checkSize() error {
	deviceLimit := MaxChainBytes - RecoveryReserveBytes
	root := c.Root().Sign
	bodies := 0
	for i, entry := range c.entries {
		size := len(c.entries.encode(i))
		bodies += size + len(binary.AppendUvarint(nil, uint64(size)))
		if total := bodies + len(binary.AppendUvarint(nil, uint64(i+1))); i > 0 && !bytes.Equal(entry.Signer, root) && total > deviceLimit {
			return fmt.Errorf("%w: entry %d of a device ends at %d bytes, at most %d", ErrChainTooLong, i, total, deviceLimit)
		}
	}
	if total := bodies + len(binary.AppendUvarint(nil, uint64(len(c.entries)))); total > MaxChainBytes {
		return fmt.Errorf("%w: more than %d bytes", ErrChainTooLong, MaxChainBytes)
	}
	return nil
}

// MaxClockSkew is how far after the clock of the adopter an entry may be dated.
const MaxClockSkew = 24 * time.Hour

// VerifyAt runs Verify and refuses an entry dated more than MaxClockSkew after now (ErrEntryTime).
func (c Chain) VerifyAt(now time.Time) error {
	if err := c.Verify(); err != nil {
		return err
	}
	for i, entry := range c.entries {
		if entry.Time.After(now.Add(MaxClockSkew)) {
			return fmt.Errorf("%w: entry %d is dated after the clock", ErrEntryTime, i)
		}
	}
	return nil
}

func (c Chain) Root() RecoveryPublicKey {
	if len(c.entries) == 0 || c.entries[0].Genesis == nil {
		return RecoveryPublicKey{}
	}
	recovery := c.entries[0].Genesis.Recovery
	return RecoveryPublicKey{Sign: slices.Clone(recovery.Sign), Box: recovery.Box}
}

// GetRoster replays the entries into the devices the chain lists.
func (c Chain) GetRoster() Roster {
	devices := newDeviceSet(c.Root().Sign)
	for _, entry := range c.entries[min(1, len(c.entries)):] {
		devices.apply(entry)
	}
	return Roster{chain: c, devices: devices}
}

// GetKeyHistory returns the account keys the chain records across its epochs.
func (c Chain) GetKeyHistory() KeyHistory { return KeyHistory{chain: c} }

func checkDeviceName(name string) error {
	if len(name) > maxDeviceName {
		return fmt.Errorf("%w: %d bytes, at most %d", ErrDeviceName, len(name), maxDeviceName)
	}
	if !utf8.ValidString(name) {
		return fmt.Errorf("%w: not UTF-8", ErrDeviceName)
	}
	if slices.ContainsFunc([]rune(name), unicode.IsControl) {
		return fmt.Errorf("%w: a control character", ErrDeviceName)
	}
	return nil
}

func (c Chain) getForkIndex(other Chain) int {
	for i := range min(len(c.entries), len(other.entries)) {
		if c.entries.getHash(i) != other.entries.getHash(i) {
			return i
		}
	}
	return -1
}

// IsPreferredOver reports whether c replaces other at a fork: both chains have the same root, and at the first entry where they differ the
// entry of c is signed by the root while the entry of other is not. When both are signed by the root the entry with the lower hash
// wins, so every device settles on the same chain. Every entry of other from that index on is void.
func (c Chain) IsPreferredOver(other Chain) bool {
	i := c.getForkIndex(other)
	if i < 1 || !bytes.Equal(c.Root().Sign, other.Root().Sign) {
		return false
	}
	root := c.Root().Sign
	mine, theirs := c.entries[i], other.entries[i]
	isMineRoot, isTheirsRoot := bytes.Equal(mine.Signer, root), bytes.Equal(theirs.Signer, root)
	if isMineRoot && isTheirsRoot {
		mineHash, theirsHash := c.entries.getHash(i), other.entries.getHash(i)
		return bytes.Compare(mineHash[:], theirsHash[:]) < 0
	}
	return isMineRoot
}

// IsSignedSince reports whether an entry after the prefix was signed by the key.
func (c Chain) IsSignedSince(prefix Chain, sign ed25519.PublicKey) bool {
	for i := len(prefix.entries); i < len(c.entries); i++ {
		if bytes.Equal(c.entries[i].Signer, sign) {
			return true
		}
	}
	return false
}
