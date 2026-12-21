package share

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

const sealedKeySize = 4 + keySize

// Opener opens a box sealed to the account of this device for the sync plugin.
type Opener func(ctx context.Context, boxContext, sealed []byte) ([]byte, error)

// LogCodec reads what a log entry seals: the name of the share, the key of the epoch before and the change the owner
// records, and writes and reads the keys a reader holds.
type LogCodec interface {
	OpenBody(key [32]byte, shareID []byte, epoch uint32, sealed []byte) (Body, error)
	OpenPreviousKey(newer [32]byte, shareID []byte, epoch uint32, sealed []byte) ([32]byte, error)
	ParseOwnerBody(raw []byte) (OwnerBody, error)
	EncodeKeys(keys Keys) ([]byte, error)
	ParseKeys(raw []byte) (Keys, error)
}

// Authors tells which signing keys of the owner may be the author of an entry at its position in a log, and the boundary
// a log must reach for an entry of a revoked device to count.
type Authors interface {
	IsTrustedAt(signKey, log []byte, version uint64, entryID [32]byte) bool
	NewBoundaryPins(log []byte) identity.BoundaryPins
}

// Rules are what a reader or the owner checks a share log against. Reader is the root key of the reader, nil for the
// owner.
type Rules struct {
	ShareRootID []byte
	Reader      []byte
	Authors     Authors
	Open        Opener
	Codec       LogCodec
	Format      LogFormat
	LogID       []byte
}

// Position is what a reader knows of a share log it has verified: its last entry, the commitment of the key of its
// epoch, the keys it holds and whether the share still reads.
type Position struct {
	VaultID    []byte
	Version    uint64
	HeadID     [32]byte
	Epoch      uint32
	Commitment []byte
	Keys       Keys
	Name       string
	IsActive   bool
	IsEnded    bool
}

// Follower verifies the entries of a share log one after the other and keeps the position they lead to.
type Follower struct {
	rules    Rules
	position Position
	previous map[uint32][]byte
	named    []*LogEntry
}

// NewFollower returns a follower that continues from the position.
func NewFollower(rules Rules, position Position) *Follower {
	return &Follower{rules: rules, position: position, previous: map[uint32][]byte{}, named: nil}
}

// GetPosition returns the position after the entries followed so far.
func (f *Follower) GetPosition() Position { return f.position }

// Follow verifies the entries, which must continue the position, then takes the key of the last epoch from the seal
// the server keeps for the reader and walks back to the keys of the epochs before. The seal counts only for an active
// reader that lacks the key, only for the epoch of the last entry and only when it opens to the key that entry
// commits to. The entry that removes the reader ends its share; a later entry that adds the same reader again starts
// it anew, and the keys of the epochs before stay with the reader. Entries of a revoked device below its boundary
// count only when the entries reach the boundary with the recorded hash.
func (f *Follower) Follow(ctx context.Context, entries []*LogEntry, seal *ReaderSeal) error {
	pins := f.rules.Authors.NewBoundaryPins(f.rules.LogID)
	for _, entry := range entries {
		if err := f.apply(entry, pins); err != nil {
			return err
		}
	}
	if err := pins.CheckReached(f.position.Version); err != nil {
		return fmt.Errorf("%w: %w", ErrDamagedLog, err)
	}
	if err := f.takeSeal(ctx, seal); err != nil {
		return fmt.Errorf("%w: the key of epoch %d: %w", ErrDamagedLog, f.position.Epoch, err)
	}
	if err := f.walkBack(); err != nil {
		return err
	}
	f.readName()
	return nil
}

func (f *Follower) apply(entry *LogEntry, pins identity.BoundaryPins) error {
	if err := f.check(entry); err != nil {
		return fmt.Errorf("%w: entry %d: %w", ErrDamagedLog, entry.getVersion(), err)
	}
	id := f.rules.Format.GetEntryID(entry)
	if err := pins.Pin(entry.AuthorKey, entry.getVersion(), id); err != nil {
		return fmt.Errorf("%w: entry %d: %w", ErrDamagedLog, entry.getVersion(), err)
	}
	f.position.Version = entry.getVersion()
	f.position.HeadID = id
	f.position.Epoch = entry.Epoch
	if len(entry.KeyCommitment) > 0 {
		f.position.Commitment = entry.KeyCommitment
	}
	if len(entry.PrevKeySeal) > 0 {
		f.previous[entry.Epoch] = entry.PrevKeySeal
	}
	f.take(entry)
	if f.position.IsActive {
		f.named = append(f.named, entry)
	}
	return nil
}

func (f *Follower) take(entry *LogEntry) {
	isMe := bytes.Equal(entry.SubjectKey, f.rules.Reader)
	switch entry.Kind {
	case LogCreate:
		f.position.VaultID = entry.VaultID
	case LogAddReader:
		if isMe {
			f.position.IsActive, f.position.IsEnded = true, false
		}
	case LogRemoveReader:
		if isMe {
			f.end()
		}
	case LogClose:
		if f.position.IsActive {
			f.end()
		}
	default:
	}
}

func (f *Follower) end() {
	f.position.IsActive = false
	f.position.IsEnded = true
}

func (f *Follower) takeSeal(ctx context.Context, seal *ReaderSeal) error {
	if !f.position.IsActive {
		return nil
	}
	if _, isKnown := f.position.Keys.Get(f.position.Epoch); isKnown {
		return nil
	}
	if seal == nil || seal.Epoch != f.position.Epoch {
		return errNoSeal
	}
	key, err := OpenSeal(ctx, f.rules.Open, f.rules.ShareRootID, f.rules.Reader, seal.Epoch, seal.Sealed)
	if err != nil {
		return err
	}
	if !IsCommittedKey(key, f.rules.ShareRootID, seal.Epoch, f.position.Commitment) {
		return errWrongCommitment
	}
	f.position.Keys = f.position.Keys.Add(seal.Epoch, key)
	return nil
}

func (f *Follower) check(entry *LogEntry) error {
	return checkEntry(entry, f.rules, Head{Version: f.position.Version, ID: f.position.HeadID}, f.position.Epoch)
}

// Head is the last entry of a share log that verified: its version and its id.
type Head struct {
	Version uint64
	ID      [32]byte
}

// CheckLog verifies a share log from its first entry, the way a reader does without opening seals, and returns its
// head. Entries of a revoked device below its boundary count only when the log reaches the boundary with the recorded
// hash.
func CheckLog(entries []*LogEntry, rules Rules) (Head, error) {
	if len(entries) == 0 {
		return Head{}, fmt.Errorf("%w: %w", ErrDamagedLog, errNoEntry)
	}
	var head Head
	var epoch uint32
	pins := rules.Authors.NewBoundaryPins(rules.LogID)
	for _, entry := range entries {
		next, err := checkPinnedEntry(entry, rules, head, epoch, pins)
		if err != nil {
			return Head{}, fmt.Errorf("%w: entry %d: %w", ErrDamagedLog, entry.getVersion(), err)
		}
		head, epoch = next, entry.Epoch
	}
	if err := pins.CheckReached(head.Version); err != nil {
		return Head{}, fmt.Errorf("%w: %w", ErrDamagedLog, err)
	}
	return head, nil
}

func checkPinnedEntry(entry *LogEntry, rules Rules, head Head, epoch uint32, pins identity.BoundaryPins) (Head, error) {
	if err := checkEntry(entry, rules, head, epoch); err != nil {
		return Head{}, err
	}
	id := rules.Format.GetEntryID(entry)
	if err := pins.Pin(entry.AuthorKey, entry.getVersion(), id); err != nil {
		return Head{}, err
	}
	return Head{Version: entry.getVersion(), ID: id}, nil
}

func checkEntry(entry *LogEntry, rules Rules, head Head, epoch uint32) error {
	if err := rules.Format.CheckEntry(entry); err != nil {
		return err
	}
	if entry.getVersion() != head.Version+1 {
		return errWrongVersion
	}
	isFirst := entry.getVersion() == 1
	if isFirst != (entry.Kind == LogCreate) {
		return errWrongKind
	}
	if !isFirst && !bytes.Equal(entry.PrevHash, head.ID[:]) {
		return errWrongPrevious
	}
	if !bytes.Equal(entry.ShareRootID, rules.ShareRootID) {
		return errWrongShare
	}
	if entry.Epoch < epoch {
		return errEpochDown
	}
	return checkAuthor(entry, rules)
}

func checkAuthor(entry *LogEntry, rules Rules) error {
	author := entry.AuthorKey
	if !rules.Authors.IsTrustedAt(author, rules.LogID, entry.Version, rules.Format.GetEntryID(entry)) {
		return errUnknownAuthor
	}
	if len(entry.Signature) != 64 ||
		!rules.Format.VerifySignature(author, entry.Signature, rules.Format.GetEntryMessage(entry)) {
		return errBadSignature
	}
	return nil
}

func (f *Follower) readName() {
	for _, entry := range slices.Backward(f.named) {
		key, isKnown := f.position.Keys.Get(entry.Epoch)
		if !isKnown {
			continue
		}
		if body, err := f.rules.Codec.OpenBody(key, f.rules.ShareRootID, entry.Epoch, entry.ShareBody); err == nil {
			f.position.Name = body.Name
			return
		}
	}
}

func (f *Follower) walkBack() error {
	for epoch := f.position.Epoch; epoch >= 1; epoch-- {
		newer, isNewer := f.position.Keys.Get(epoch)
		if _, isOlder := f.position.Keys.Get(epoch - 1); !isNewer || isOlder {
			continue
		}
		sealed, isSealed := f.previous[epoch]
		if !isSealed {
			continue
		}
		older, err := f.rules.Codec.OpenPreviousKey(newer, f.rules.ShareRootID, epoch, sealed)
		if err != nil {
			return fmt.Errorf("%w: the key of epoch %d: %w", ErrDamagedLog, epoch-1, err)
		}
		f.position.Keys = f.position.Keys.Add(epoch-1, older)
	}
	return nil
}

// SealToReader seals the key of the epoch to the account box key of the reader, for the sync plugin.
func SealToReader(random io.Reader, box [32]byte, shareID, reader []byte, epoch uint32, key [32]byte) ([]byte, error) {
	plain := append(getBigEndian(epoch), key[:]...)
	return identity.SealToAccountBox(random, box, PluginID, GetSealContext(shareID, reader, epoch), plain)
}

// OpenSeal opens the seal of an epoch key addressed to the reader.
func OpenSeal(ctx context.Context, open Opener, shareID, reader []byte, epoch uint32, sealed []byte) ([32]byte, error) {
	plain, err := open(ctx, GetSealContext(shareID, reader, epoch), sealed)
	if err != nil {
		return [32]byte{}, err
	}
	if len(plain) != sealedKeySize || binary.BigEndian.Uint32(plain[:4]) != epoch {
		return [32]byte{}, ErrCannotOpen
	}
	return [32]byte(plain[4:]), nil
}

// GetMetaHash returns the SHA-256 of the sealed metadata of a revision.
func GetMetaHash(encMeta []byte) [32]byte { return sha256.Sum256(encMeta) }

var (
	errNoSeal        = errors.New("no seal for this reader")
	errNoEntry       = errors.New("the log has no entry")
	errWrongVersion  = errors.New("the version does not follow the one before")
	errWrongKind     = errors.New("the kind does not fit the place in the log")
	errWrongPrevious = errors.New("the previous hash is not the id of the entry before")
	errWrongShare    = errors.New("the entry belongs to another share")
	errEpochDown     = errors.New("the epoch goes down")
	errUnknownAuthor = errors.New("the author is not a device of the owner")
	errBadSignature  = errors.New("the signature is not valid")
)

// ListEntriesAfter returns the entries after the one a reader verified last. The entries start at that one: the server
// must serve it again, with the id the reader stored, or it has taken the log back to an older state or made another
// one (ErrRolledBack).
func ListEntriesAfter(entries []*LogEntry, version uint64, headID [32]byte, format LogFormat) ([]*LogEntry, error) {
	if len(entries) == 0 || entries[0].getVersion() != version || format.GetEntryID(entries[0]) != headID {
		return nil, fmt.Errorf("%w: the entry %d the reader holds is not at the head of what the server serves", ErrRolledBack, version)
	}
	return entries[1:], nil
}
