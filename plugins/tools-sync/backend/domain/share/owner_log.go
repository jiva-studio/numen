package share

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
)

const (
	keyCommitmentLabel = "numen-sync/share-key-commit/v1"
	ownerStateLabel    = "numen-sync/share-owner-state/v1"
)

var (
	errNoReader            = errors.New("the owner body of an add names no reader")
	errWrongCommitment     = errors.New("the key of the owner body is not the key the entry commits to")
	errNoCommittedKey      = errors.New("the owner body of an entry that sets a key holds no key")
	errCannotOpenOwnerBody = errors.New("the owner body does not open")
)

// GetKeyCommitment returns what an entry that sets the key of an epoch commits to: the HMAC-SHA256 under the key of
// the label numen-sync/share-key-commit/v1, the share id and the epoch as 4 bytes big endian. It reveals nothing of
// the key, and no other key gives the same value.
func GetKeyCommitment(key [32]byte, shareID []byte, epoch uint32) [32]byte {
	mac := hmac.New(sha256.New, key[:])
	mac.Write([]byte(keyCommitmentLabel))
	mac.Write(shareID)
	mac.Write(getBigEndian(epoch))
	return [32]byte(mac.Sum(nil))
}

// IsCommittedKey reports whether the key is the one the commitment of an entry of the share at the epoch names.
func IsCommittedKey(key [32]byte, shareID []byte, epoch uint32, commitment []byte) bool {
	want := GetKeyCommitment(key, shareID, epoch)
	return hmac.Equal(want[:], commitment)
}

// GetOwnerStateContext returns the context the cached state of an owned share is sealed under.
func GetOwnerStateContext(shareID []byte) []byte {
	return bytes.Join([][]byte{[]byte(ownerStateLabel), shareID}, nil)
}

// OwnedShare is a row of owned-shares.json: the state of a share of the account as a device of the owner followed it
// last. Sealed is the state under a random key and Key is that key sealed to the account: the host seals at most
// 32 KiB, and the state of a share with many readers or epochs is larger. ChainHash is the SHA-256 of the account chain the
// state was verified under.
type OwnedShare struct {
	ShareRootID string `json:"shareRootId"`
	Version     uint64 `json:"version"`
	HeadID      []byte `json:"headId"`
	ChainHash   []byte `json:"chainHash"`
	Key         []byte `json:"key"`
	Sealed      []byte `json:"sealed"`
}

// SealOwnerPosition returns the JSON of the position sealed with the key under XChaCha20-Poly1305, bound to the share.
func SealOwnerPosition(random io.Reader, key [32]byte, shareID []byte, position OwnerPosition) ([]byte, error) {
	raw, err := position.Encode()
	if err != nil {
		return nil, err
	}
	return seal(random, key, GetOwnerStateContext(shareID), raw)
}

// OpenOwnerPosition answers ErrCannotOpen for a position sealed with another key or bound to another share.
func OpenOwnerPosition(key [32]byte, shareID, sealed []byte) (OwnerPosition, error) {
	raw, err := open(key, GetOwnerStateContext(shareID), sealed)
	if err != nil {
		return OwnerPosition{}, err
	}
	return ParseOwnerPosition(raw)
}

// OwnerPosition is what the owner knows of a share log it has verified: its last entry, the folder, the key of every
// epoch and every reader, the removed ones too. KeyAccountEpoch is the account epoch the owner body of the last entry that set a key records.
type OwnerPosition struct {
	VaultID         []byte   `json:"vaultId"`
	Version         uint64   `json:"version"`
	HeadID          [32]byte `json:"headId"`
	Epoch           uint32   `json:"epoch"`
	Folder          string   `json:"folder"`
	Keys            Keys     `json:"keys"`
	Readers         []Reader `json:"readers"`
	IsClosed        bool     `json:"isClosed"`
	KeyAccountEpoch uint32   `json:"keyAccountEpoch,omitempty"`
}

// Encode returns the JSON of the position.
func (p OwnerPosition) Encode() ([]byte, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return nil, fmt.Errorf("encode the owner position: %w", err)
	}
	return raw, nil
}

// ParseOwnerPosition reads the JSON of a position.
func ParseOwnerPosition(raw []byte) (OwnerPosition, error) {
	var position OwnerPosition
	if err := json.Unmarshal(raw, &position); err != nil {
		return OwnerPosition{}, fmt.Errorf("read the owner position: %w", err)
	}
	return position, nil
}

// OwnerFollower verifies the entries of a share log the way a reader does, opens the owner body of each and applies
// the change it records.
type OwnerFollower struct {
	rules    Rules
	position OwnerPosition
}

// NewOwnerFollower returns a follower that continues from the position.
func NewOwnerFollower(rules Rules, position OwnerPosition) *OwnerFollower {
	return &OwnerFollower{rules: rules, position: position}
}

// GetPosition returns the position after the entries followed so far.
func (f *OwnerFollower) GetPosition() OwnerPosition { return f.position }

// Follow verifies the entries, which must continue the position, and applies the owner body of each. The key an entry
// sets has to be the key it commits to. Entries of a revoked device below its boundary count only when the entries
// reach the boundary with the recorded hash.
func (f *OwnerFollower) Follow(ctx context.Context, entries []*LogEntry) error {
	pins := f.rules.Authors.NewBoundaryPins(f.rules.LogID)
	for _, entry := range entries {
		if err := f.apply(ctx, entry, pins); err != nil {
			return fmt.Errorf("%w: entry %d: %w", ErrDamagedLog, entry.getVersion(), err)
		}
	}
	if err := pins.CheckReached(f.position.Version); err != nil {
		return fmt.Errorf("%w: %w", ErrDamagedLog, err)
	}
	return nil
}

func (f *OwnerFollower) apply(ctx context.Context, entry *LogEntry, pins identity.BoundaryPins) error {
	head := Head{Version: f.position.Version, ID: f.position.HeadID}
	next, err := checkPinnedEntry(entry, f.rules, head, f.position.Epoch, pins)
	if err != nil {
		return err
	}
	plain, err := f.rules.Open(ctx, GetOwnerBodyContext(f.rules.ShareRootID, entry.Version), entry.OwnerBody)
	if err != nil {
		return fmt.Errorf("%w: %w", errCannotOpenOwnerBody, err)
	}
	body, err := ParseOwnerBody(plain)
	if err != nil {
		return err
	}
	if err := f.change(entry, body); err != nil {
		return err
	}
	f.position.Version, f.position.HeadID, f.position.Epoch = next.Version, next.ID, entry.Epoch
	return nil
}

func (f *OwnerFollower) change(entry *LogEntry, body OwnerBody) error {
	if len(entry.KeyCommitment) > 0 {
		if err := f.addKey(entry, body.Key); err != nil {
			return err
		}
		f.position.KeyAccountEpoch = body.AccountEpoch
	}
	switch entry.Kind {
	case LogCreate:
		f.position.VaultID, f.position.Folder = entry.VaultID, NormalizeFolder(body.Folder)
	case LogAddReader:
		if body.Reader == nil || !bytes.Equal(body.Reader.Root, entry.SubjectKey) {
			return errNoReader
		}
		reader := *body.Reader
		reader.AddedAt, reader.RemovedAt = body.At, time.Time{}
		f.position.Readers = SetReader(f.position.Readers, reader)
	case LogRemoveReader:
		f.position.Readers = MarkReaderRemoved(f.position.Readers, entry.SubjectKey, body.At)
	case LogUpdate:
		f.position.Folder = NormalizeFolder(body.Folder)
	case LogClose:
		f.position.IsClosed = true
		f.position.Readers = MarkAllRemoved(f.position.Readers, body.At)
	default:
	}
	return nil
}

func (f *OwnerFollower) addKey(entry *LogEntry, raw []byte) error {
	if len(raw) != keySize {
		return errNoCommittedKey
	}
	key := [32]byte(raw)
	if !IsCommittedKey(key, f.rules.ShareRootID, entry.Epoch, entry.KeyCommitment) {
		return errWrongCommitment
	}
	f.position.Keys = f.position.Keys.Add(entry.Epoch, key)
	return nil
}
