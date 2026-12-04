package share

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
)

const (
	keySize      = 32
	maxLabelSize = 200
)

// MaxReaders is the most active readers of one share; removed readers do not count.
const MaxReaders = syncprotocol.MaxShareReaders

// Phase is how far the owner got with a share.
type Phase string

const (
	// PhaseCreated means the share root exists and the files of the folder are not all rewrapped yet.
	PhaseCreated Phase = "created"
	// PhaseRewrapped means every file of the folder is a share revision; no reader was added yet.
	PhaseRewrapped Phase = "rewrapped"
	// PhaseActive means a reader was added.
	PhaseActive Phase = "active"
)

// The states of a sharing as the owner lists it.
const (
	// StateNotShared is a folder with no share.
	StateNotShared = "notShared"
	// StateCreating is a share whose files are not rewrapped yet.
	StateCreating = "creating"
	// StateActive is a share that takes readers.
	StateActive = "active"
	// StateRemoved is a reader the owner removed.
	StateRemoved = "removed"
)

// Progress is a row of shares.json: where this device stands with a share it made.
type Progress struct {
	ShareRootID string `json:"shareRootId"`
	Phase       Phase  `json:"phase"`
}

// KeyEntry is the key of one epoch.
type KeyEntry struct {
	Epoch uint32 `json:"epoch"`
	Key   []byte `json:"key"`
}

// Keys are the keys of the epochs of a share.
type Keys []KeyEntry

func (k Keys) Get(epoch uint32) ([32]byte, bool) {
	for _, one := range k {
		if one.Epoch == epoch && len(one.Key) == keySize {
			return [32]byte(one.Key), true
		}
	}
	return [32]byte{}, false
}

// Add returns the keys with the key of the epoch set.
func (k Keys) Add(epoch uint32, key [32]byte) Keys {
	next := make(Keys, 0, len(k)+1)
	for _, one := range k {
		if one.Epoch != epoch {
			next = append(next, one)
		}
	}
	return append(next, KeyEntry{Epoch: epoch, Key: key[:]})
}

// Encode returns the JSON of the keys.
func (k Keys) Encode() ([]byte, error) {
	raw, err := json.Marshal([]KeyEntry(k))
	if err != nil {
		return nil, fmt.Errorf("encode the share keys: %w", err)
	}
	return raw, nil
}

// ParseKeys reads the JSON of keys.
func ParseKeys(raw []byte) (Keys, error) {
	var keys []KeyEntry
	if err := json.Unmarshal(raw, &keys); err != nil {
		return nil, fmt.Errorf("read the share keys: %w", err)
	}
	return Keys(keys), nil
}

// Reader is a person the owner shares a folder with: its root key, the account box key the owner seals keys to, the
// label the owner gave it and the times it was added and removed.
type Reader struct {
	Root        []byte    `json:"root"`
	Box         []byte    `json:"box"`
	Label       string    `json:"label"`
	Fingerprint string    `json:"fingerprint"`
	AddedAt     time.Time `json:"addedAt,omitzero"`
	RemovedAt   time.Time `json:"removedAt,omitzero"`
}

// IsActive reports whether the reader reads the folder now.
func (r Reader) IsActive() bool { return r.RemovedAt.IsZero() }

// GetState returns the state of the reader as the owner lists it.
func (r Reader) GetState() string {
	if r.IsActive() {
		return StateActive
	}
	return StateRemoved
}

// ErrForeignChain means a chain served for a reader is not a chain of the account the owner added.
var ErrForeignChain = errors.New("the chain is not the chain of the reader")

// GetCurrentBox returns the account box key of the latest epoch of a chain of the reader. The chain must verify, have the
// root of the reader and hold the box the owner recorded, so a server can hold back a newer box but cannot give another.
func (r Reader) GetCurrentBox(raw []byte) ([32]byte, error) {
	chain, err := identity.ParseChain(raw)
	if err != nil {
		return [32]byte{}, fmt.Errorf("%w: %w", ErrForeignChain, err)
	}
	if !bytes.Equal(chain.Root().Sign, r.Root) {
		return [32]byte{}, fmt.Errorf("%w: it has another root", ErrForeignChain)
	}
	if len(r.Box) != keySize || !chain.GetKeyHistory().HasAccountBoxKey([32]byte(r.Box)) {
		return [32]byte{}, fmt.Errorf("%w: it does not hold the box of the reader", ErrForeignChain)
	}
	return chain.GetKeyHistory().AccountBoxKey(), nil
}

// OwnerBody is what the owner seals into a log entry for its own devices: the change of that entry only. CREATE holds
// the folder and the key of epoch 0, ADD_READER the reader, REMOVE_READER and ROTATE the key of the new epoch, UPDATE
// the folder, CLOSE only the time. Its size depends on no count of readers or epochs. AccountEpoch is the epoch of the account
// keys of the device that sealed a body holding a key: a device of a later epoch finds the key held by a revoked device.
type OwnerBody struct {
	Folder       string    `json:"folder,omitempty"`
	Key          []byte    `json:"key,omitempty"`
	Reader       *Reader   `json:"reader,omitempty"`
	AccountEpoch uint32    `json:"accountEpoch,omitempty"`
	At           time.Time `json:"at"`
}

// Encode returns the JSON of the body.
func (b OwnerBody) Encode() ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, fmt.Errorf("encode the owner body: %w", err)
	}
	return raw, nil
}

// ParseOwnerBody reads the JSON of an owner body.
func ParseOwnerBody(raw []byte) (OwnerBody, error) {
	var body OwnerBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return OwnerBody{}, fmt.Errorf("read the owner body: %w", err)
	}
	return body, nil
}

// Root is a share as the owner knows it from its log, with the rotation mark the server keeps for it.
type Root struct {
	ID       []byte
	VaultID  []byte
	Folder   string
	Epoch    uint32
	Keys     Keys
	Readers  []Reader
	Version  uint64
	HeadID   [32]byte
	IsClosed bool
	Phase    Phase
	Rotation RotationMark
	Account  AccountEpochs
}

// AccountEpochs are the epoch of the account keys the current key of a share was sealed under, 0 for a key whose entry records none,
// and the epoch of the account keys of this device. A device revoked since the key was sealed holds the key.
type AccountEpochs struct {
	Key    uint32
	Device uint32
}

// RotationMark is the epoch of a share at which one of its readers revoked a device. The revoked device holds the key of that epoch,
// so the owner rotates the key above it before it appends any other entry. IsSet false means no reader revoked a device since.
type RotationMark struct {
	Epoch uint32
	IsSet bool
}

// IsRotationDue reports whether the key of the open share must be rotated: a reader revoked a device at the current epoch or later, or
// the owner revoked a device since the key was sealed.
func (r Root) IsRotationDue() bool {
	if r.IsClosed {
		return false
	}
	return (r.Rotation.IsSet && r.Epoch <= r.Rotation.Epoch) || r.Account.Key < r.Account.Device
}

// GetKey returns the key of the current epoch.
// CountActiveReaders returns how many readers read the folder now.
func (r Root) CountActiveReaders() int {
	count := 0
	for _, one := range r.Readers {
		if one.IsActive() {
			count++
		}
	}
	return count
}

func (r Root) GetKey() ([32]byte, bool) { return r.Keys.Get(r.Epoch) }

// FindReaderByFingerprint returns the active reader with the account fingerprint.
func (r Root) FindReaderByFingerprint(fingerprint string) (Reader, bool) {
	for _, one := range r.Readers {
		if one.IsActive() && one.Fingerprint == fingerprint {
			return one, true
		}
	}
	return Reader{}, false
}

func (r Root) GetState() string {
	if r.Phase == PhaseCreated {
		return StateCreating
	}
	return StateActive
}

func FindRoot(roots []Root, folder string) (Root, bool) {
	for _, one := range roots {
		if !one.IsClosed && isSameFolder(one.Folder, folder) {
			return one, true
		}
	}
	return Root{}, false
}

func isSameFolder(first, second string) bool {
	one, other := getSegments(first), getSegments(second)
	return len(one) == len(other) && hasPrefix(one, other)
}

// FindRootOf returns the open share that holds the file.
func FindRootOf(roots []Root, filePath string) (Root, bool) {
	for _, one := range roots {
		if _, isUnder := GetRelativePath(one.Folder, filePath); isUnder && !one.IsClosed {
			return one, true
		}
	}
	return Root{}, false
}

func FindRootByID(roots []Root, id []byte) (Root, bool) {
	for _, one := range roots {
		if bytes.Equal(one.ID, id) {
			return one, true
		}
	}
	return Root{}, false
}

// ListFolders returns the folders of the open shares.
func ListFolders(roots []Root) []string {
	var folders []string
	for _, one := range roots {
		if !one.IsClosed {
			folders = append(folders, one.Folder)
		}
	}
	return folders
}

// CheckReader refuses a label over 200 bytes, a reader the folder has already, and a label that another person used before unless the owner
// confirmed the change. root is the root key of the person the code names.
func CheckReader(readers []Reader, root []byte, label string, isConfirmed bool) error {
	if len(label) > maxLabelSize {
		return ErrLabelTooLong
	}
	for _, one := range readers {
		if bytes.Equal(one.Root, root) && one.IsActive() {
			return ErrAlreadyReader
		}
	}
	if isConfirmed {
		return nil
	}
	for _, one := range readers {
		if strings.EqualFold(one.Label, label) && !bytes.Equal(one.Root, root) {
			return ErrChangedIdentity
		}
	}
	return nil
}

// SetReader returns the readers with the reader added, or replaced when the root key is listed already.
func SetReader(readers []Reader, reader Reader) []Reader {
	next := make([]Reader, 0, len(readers)+1)
	for _, one := range readers {
		if !bytes.Equal(one.Root, reader.Root) {
			next = append(next, one)
		}
	}
	return append(next, reader)
}

func MarkReaderRemoved(readers []Reader, root []byte, at time.Time) []Reader {
	next := make([]Reader, len(readers))
	for i, one := range readers {
		next[i] = one
		if bytes.Equal(one.Root, root) {
			next[i].RemovedAt = at
		}
	}
	return next
}

// MarkAllRemoved returns the readers with every active reader marked removed at the time.
func MarkAllRemoved(readers []Reader, at time.Time) []Reader {
	next := make([]Reader, len(readers))
	for i, one := range readers {
		next[i] = one
		if one.IsActive() {
			next[i].RemovedAt = at
		}
	}
	return next
}
