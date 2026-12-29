// Package vaultlink is how a local vault is tied to a synced vault: the link kept in the vault, the entries of
// the catalog that name synced vaults and the keys that seal them.
package vaultlink

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"
)

const (
	catalogContext  = "numen-sync/catalog/v1"
	stateKeyContext = "numen-sync/state-key/v1"
)

// ErrNotConnected means a vault has no link.
var ErrNotConnected = errors.New("the vault is not connected to a synced vault")

// ErrUnsent means a vault has changes that did not reach the sync server.
var ErrUnsent = errors.New("changes of the vault have not reached the sync server")

// ErrOtherServer means the link of a vault was made with another sync server than the current one, so the vault is
// not connected to the current one.
var ErrOtherServer = fmt.Errorf("%w: its link belongs to another sync server", ErrNotConnected)

var errNoKeys = errors.New("the vault has no key")

// FeedCursor is the place in the file change feed of the host that the vault was read up to.
type FeedCursor struct {
	FeedID string
	Seq    int64
}

// Link ties a local vault to its synced vault. Server is the normalized address of the sync server the link was made with.
type Link struct {
	Server         string
	RemoteVaultID  string
	SealedKey      []byte
	LaterKeys      []SealedKey
	CatalogName    string
	ServerSeq      uint64
	HighSeq        uint64
	FeedCursor     FeedCursor
	RestoreEpochID []byte
	Recovery       *RecoveryProgress
	Removed        []RemovedFile
	Retired        []RetiredFile
	Kind           string
	Received       *ShareRecord
	UploadFailures []UploadFailure
}

// IsOnServer reports whether the link was made with the sync server at the normalized address.
func (l *Link) IsOnServer(address string) bool { return l.Server == address }

// GetNewestKeyEpoch returns the epoch of the newest key the link keeps: 0 while it keeps only the first key.
func (l *Link) GetNewestKeyEpoch() uint32 {
	if len(l.LaterKeys) == 0 {
		return 0
	}
	return l.LaterKeys[len(l.LaterKeys)-1].Epoch
}

// RemoteVault is a synced vault of the account, with its last name.
type RemoteVault struct {
	RemoteID    string
	Name        string
	IsConnected bool
	SizeBytes   uint64
}

// CatalogBody is what an entry of the catalog seals: the vault on the computer that wrote it, the name and the
// keys of the synced vault by epoch. A body with Removed set is the newest entry of a vault whose cloud copy was
// deleted: the vault is unlinked and not listed any more.
type CatalogBody struct {
	LocalID string
	Name    string
	Key     []byte
	Keys    []VaultKey
	Removed bool
}

// VaultKey is a key of a synced vault with the epoch of the account keys it was made under.
type VaultKey struct {
	Epoch uint32
	Key   []byte
}

// GetKeys returns every key of the vault by epoch: the keys the body lists, or the one key of epoch 0 of a body that lists none.
func (b CatalogBody) GetKeys() []VaultKey {
	if len(b.Keys) > 0 {
		return b.Keys
	}
	return []VaultKey{{Epoch: 0, Key: b.Key}}
}

// GetCatalogContext returns the context the body of an entry of the version is sealed under.
func GetCatalogContext(vaultID []byte, version uint64) []byte {
	sealed := append([]byte(catalogContext), vaultID...)
	return binary.BigEndian.AppendUint64(sealed, version)
}

// GetStateKeyContext returns the context the vault key in link.json is sealed under.
func GetStateKeyContext(remoteID []byte) []byte {
	return append([]byte(stateKeyContext), remoteID...)
}

// IsRemoteID reports whether text is the hex form of the id of a synced vault.
func IsRemoteID(text string) bool {
	_, err := hex.DecodeString(text)
	return err == nil
}

// RemovedFile is a file this device removed on the server: its id, its path, the revision of the removal and its
// signed version. A restored server that holds the file again gets the removal sent again.
type RemovedFile struct {
	FileID    []byte
	Path      string
	HeadRev   []byte
	Version   uint64
	RemovedAt int64
}

// CreateRemovedFile returns the removal of the file, made at the time.
func CreateRemovedFile(fileID []byte, path string, headRev []byte, version uint64, at time.Time) RemovedFile {
	return RemovedFile{FileID: fileID, Path: path, HeadRev: headRev, Version: version, RemovedAt: at.Unix()}
}

// AddRemoved records a removal in place of an older one of the same file.
func (l *Link) AddRemoved(one RemovedFile) {
	l.Removed = slices.DeleteFunc(l.Removed, func(old RemovedFile) bool { return bytes.Equal(old.FileID, one.FileID) })
	l.Removed = append(l.Removed, one)
}

// RecoveryProgress is what a recovery of one vault has still to examine: the ids of the files, 16 bytes each.
type RecoveryProgress struct {
	Pending [][]byte
}

// IsRecoveryPending reports whether the recovery of the vault has the file still to examine: every file is, before
// the recovery wrote its progress.
func (l *Link) IsRecoveryPending(fileID []byte) bool {
	return l.Recovery == nil || slices.ContainsFunc(l.Recovery.Pending, func(id []byte) bool { return bytes.Equal(id, fileID) })
}

// SealedKey is a vault key of an epoch after the first, sealed by the core.
type SealedKey struct {
	Epoch  uint32
	Sealed []byte
}

// GetEpochKeyContext returns the context the vault key of an epoch after the first is sealed under in link.json.
func GetEpochKeyContext(remoteID []byte, epoch uint32) []byte {
	return binary.BigEndian.AppendUint32(GetStateKeyContext(remoteID), epoch)
}

// Sealer seals and opens data under the keys of the account.
type Sealer interface {
	SealData(ctx context.Context, dataContext, plain []byte) ([]byte, error)
	OpenData(ctx context.Context, dataContext, sealed []byte) ([]byte, error)
}

// SealKeys returns the key of the first epoch sealed for link.json, and the keys after it each sealed under its epoch. The first key is epoch 0.
func SealKeys(ctx context.Context, sealer Sealer, remoteID []byte, keys []VaultKey) ([]byte, []SealedKey, error) {
	if len(keys) == 0 {
		return nil, nil, errNoKeys
	}
	first, err := sealer.SealData(ctx, GetStateKeyContext(remoteID), keys[0].Key)
	if err != nil {
		return nil, nil, fmt.Errorf("seal the vault key: %w", err)
	}
	var later []SealedKey
	for _, key := range keys[1:] {
		sealed, err := sealer.SealData(ctx, GetEpochKeyContext(remoteID, key.Epoch), key.Key)
		if err != nil {
			return nil, nil, fmt.Errorf("seal the vault key of epoch %d: %w", key.Epoch, err)
		}
		later = append(later, SealedKey{Epoch: key.Epoch, Sealed: sealed})
	}
	return first, later, nil
}

// OpenKeys returns the keys of the link by epoch. The first key is epoch 0.
func OpenKeys(ctx context.Context, sealer Sealer, link Link) ([]VaultKey, error) {
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return nil, fmt.Errorf("read the remote id of the link: %w", err)
	}
	first, err := sealer.OpenData(ctx, GetStateKeyContext(remote), link.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("open the vault key: %w", err)
	}
	keys := []VaultKey{{Epoch: 0, Key: first}}
	for _, one := range link.LaterKeys {
		key, err := sealer.OpenData(ctx, GetEpochKeyContext(remote, one.Epoch), one.Sealed)
		if err != nil {
			return nil, fmt.Errorf("open the vault key of epoch %d: %w", one.Epoch, err)
		}
		keys = append(keys, VaultKey{Epoch: one.Epoch, Key: key})
	}
	return keys, nil
}

// GetNewestEpoch returns the highest epoch of the keys, 0 for none.
func GetNewestEpoch(keys []VaultKey) uint32 {
	var newest uint32
	for _, key := range keys {
		newest = max(newest, key.Epoch)
	}
	return newest
}

const (
	// KindOwn is a link of a vault the person syncs with its own account.
	KindOwn = "own"
	// KindReceived is a link of a vault that is a share of another person.
	KindReceived = "received"
)

// IsReceived reports whether the link is of a vault received from another person, with the record of its share.
func (l *Link) IsReceived() bool { return l.Kind == KindReceived && l.Received != nil }

// ShareRecord is what a received vault knows of its share: the share, the pinned root of the owner, the sealed keys,
// the last entry of the share log it verified and the commitment of the key of its epoch.
type ShareRecord struct {
	ShareRootID   string
	OwnerRoot     []byte
	OwnerChain    []byte
	SealedKeys    []byte
	ServerVersion uint64
	HeadID        []byte
	VaultID       []byte
	Epoch         uint32
	KeyCommitment []byte
	Name          string
	IsEnded       bool
	Seen          map[string]SeenRevision
}

// SeenRevision is the newest revision a received share served for a file: its id and its signed version.
type SeenRevision struct {
	RevID   []byte
	Version uint64
}

// IsRegressed reports whether the revision is older than the newest one the share served for the file: a lower
// version, or the same version with another id.
func (r *ShareRecord) IsRegressed(fileID, revID []byte, version uint64) bool {
	seen, isSeen := r.Seen[hex.EncodeToString(fileID)]
	if !isSeen {
		return false
	}
	return version < seen.Version || (version == seen.Version && !bytes.Equal(seen.RevID, revID))
}

// RecordRevision remembers that the share served the revision as the newest of the file.
func (r *ShareRecord) RecordRevision(fileID, revID []byte, version uint64) {
	if r.Seen == nil {
		r.Seen = map[string]SeenRevision{}
	}
	r.Seen[hex.EncodeToString(fileID)] = SeenRevision{RevID: revID, Version: version}
}

// RetiredFile is a file another computer removed and this device applied: its id and the signed version of the removal.
type RetiredFile struct {
	FileID    []byte
	Version   uint64
	RemovedAt int64
}

// CreateRetiredFile returns the removal of the file at the version, applied at the time.
func CreateRetiredFile(fileID []byte, version uint64, at time.Time) RetiredFile {
	return RetiredFile{FileID: fileID, Version: version, RemovedAt: at.Unix()}
}

// AddRetired records the removal of a file in place of an older one.
func (l *Link) AddRetired(one RetiredFile) {
	l.Retired = slices.DeleteFunc(l.Retired, func(old RetiredFile) bool { return bytes.Equal(old.FileID, one.FileID) })
	l.Retired = append(l.Retired, one)
}

// FloorRetention is how long a device keeps the version at which a file was removed. It exceeds any realistic time
// offline, so an old signed revision of a removed file stays refused for that long.
const FloorRetention = 2 * 365 * 24 * time.Hour

// HasExpiredFloors reports whether a floor was removed more than FloorRetention before now, so PruneFloors would drop it.
func (l *Link) HasExpiredFloors(now time.Time) bool {
	limit := now.Add(-FloorRetention).Unix()
	return slices.ContainsFunc(l.Removed, func(one RemovedFile) bool { return one.RemovedAt < limit }) ||
		slices.ContainsFunc(l.Retired, func(one RetiredFile) bool { return one.RemovedAt < limit })
}

// PruneFloors drops the floors removed more than FloorRetention before now. Nothing else drops a floor.
func (l *Link) PruneFloors(now time.Time) {
	limit := now.Add(-FloorRetention).Unix()
	l.Removed = slices.DeleteFunc(l.Removed, func(one RemovedFile) bool { return one.RemovedAt < limit })
	l.Retired = slices.DeleteFunc(l.Retired, func(one RetiredFile) bool { return one.RemovedAt < limit })
}

// GetFloor returns the highest signed version at which this device saw the file removed, or 0 for a file it never saw
// removed. A revision of the file at or below it is older than the removal.
func (l *Link) GetFloor(fileID []byte) uint64 {
	var floor uint64
	for _, one := range l.Removed {
		if bytes.Equal(one.FileID, fileID) {
			floor = max(floor, one.Version)
		}
	}
	for _, one := range l.Retired {
		if bytes.Equal(one.FileID, fileID) {
			floor = max(floor, one.Version)
		}
	}
	return floor
}

// ErrNoVaults means the list of vaults of this installation is empty, or no vault of it has a folder to keep a copy in.
var ErrNoVaults = errors.New("the installation has no vault to keep the copy in")

// FolderMissingError means the folder of a vault is gone from the disk.
type FolderMissingError struct {
	Name string
	Path string
}

func (e FolderMissingError) Error() string {
	return fmt.Sprintf("the folder %s of the vault %s is missing", e.Path, e.Name)
}

// MergeRetired records each removal of the list unless the link already holds a removal of the same file at a version
// that is not lower.
func (l *Link) MergeRetired(others []RetiredFile) {
	for _, one := range others {
		at := slices.IndexFunc(l.Retired, func(old RetiredFile) bool { return bytes.Equal(old.FileID, one.FileID) })
		if at < 0 || l.Retired[at].Version < one.Version {
			l.AddRetired(one)
		}
	}
}

// UploadRetryAfter is how long a file whose body the storage rejected waits before the same content is sent again.
const UploadRetryAfter = 6 * time.Hour

// UploadFailure is a file whose body the storage rejected: its path, the hash of the content sent, the answer of the
// storage and the unix time of the upload.
type UploadFailure struct {
	Path     string
	Hash     string
	Reason   string
	FailedAt int64
}

// IsWaiting reports whether content of the hash is held back at now: it is the content the storage rejected and
// UploadRetryAfter has not passed since.
func (f UploadFailure) IsWaiting(hash string, now time.Time) bool {
	return f.Hash == hash && now.Before(time.Unix(f.FailedAt, 0).Add(UploadRetryAfter))
}

// DataEntries is what the sync keeps of the declared files of the service folder of a vault: the masks that sync, the
// entry of each, and whether the next pull reads the whole vault again.
type DataEntries struct {
	Masks           []string
	Sources         map[string]DataSource
	IsListingNeeded bool
}

// GetSyncingMasks returns the masks whose entry is on and was not turned off since the mask was kept.
func (e DataEntries) GetSyncingMasks(switches map[DataKey]DataSwitch) []string {
	var masks []string
	for _, mask := range e.Masks {
		source := e.Sources[mask]
		if current := switches[source.Key]; !current.IsOff && current.Offs == source.Offs {
			masks = append(masks, mask)
		}
	}
	return masks
}

// DataKey names a declared entry of the data of a vault: its owner, empty for the core, and its id.
type DataKey struct {
	Owner string
	ID    string
}

// DataSwitch is whether an entry syncs on this device, and how many times it was turned off.
type DataSwitch struct {
	IsOff bool
	Offs  int
}

// DataSource is the entry a kept mask is of, and how many times it was turned off when the mask was kept.
type DataSource struct {
	Key  DataKey
	Offs int
}
