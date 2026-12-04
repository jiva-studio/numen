// Package transfer holds what the steps of a pass over a synced vault take and give: the files pulled, scanned
// and committed.
package transfer

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// CommitStatus is how the server took a file.
type CommitStatus int

const (
	// Committed means the revision is the head of its file now.
	Committed CommitStatus = iota + 1
	// ParentMismatch means the head of the file is not the revision the file was changed from.
	ParentMismatch
	// PathTaken means another file of the vault has the path.
	PathTaken
	// CaseClash means another file of the vault has a name that differs from the path in letter case only.
	CaseClash
	// TooLarge means the sealed file is larger than the server stores.
	TooLarge
	// StaleEpoch means the share the note belongs to moved to another epoch, so the device must read the share log.
	StaleEpoch
	// StorageRejected means the blob storage answered the upload of the body with an error a repeat of the same body
	// gets again; the Failure of the outcome says which.
	StorageRejected
)

// EpochKey is a key of the synced vault made under the account keys of an epoch.
type EpochKey struct {
	Epoch uint32
	Key   [32]byte
}

// Vault is the synced vault: its id on the server, its key of epoch 0, which keys the hashes of paths, and its keys of
// later epochs by ascending epoch.
type Vault struct {
	ID    []byte
	Key   [32]byte
	Later []EpochKey
}

func (v Vault) GetNewest() EpochKey {
	if len(v.Later) == 0 {
		return EpochKey{Epoch: 0, Key: v.Key}
	}
	return v.Later[len(v.Later)-1]
}

func (v Vault) GetKey(epoch uint32) ([32]byte, bool) {
	if epoch == 0 {
		return v.Key, true
	}
	for _, one := range v.Later {
		if one.Epoch == epoch {
			return one.Key, true
		}
	}
	return [32]byte{}, false
}

// File is a file to commit. A file the server knows has its FileID and the revision it was changed from. A file up
// to the small file limit of the note package comes with its Content; a bigger one has Stat and is read in ranges.
type File struct {
	FileID        []byte
	ParentRev     []byte
	ParentVersion uint64
	Path          string
	Content       []byte
	ModifiedAt    int64
	Stat          *domain.FileStat
}

// Move is a file that has another path now: its record and the path it moved to.
type Move struct {
	Record FileRecord
	To     string
}

// RemoveInput is the records of the files removed from the vault, to commit as removals.
type RemoveInput struct {
	Vault   Vault
	Records []FileRecord
}

// ScanInput is the vault, the hash each synced file had when both computers last agreed, by path, the records, and
// whether the scan lists the notes written less than ten seconds ago too.
type ScanInput struct {
	VaultID          domain.VaultID
	Bases            map[string]string
	Records          []FileRecord
	IsSettlingListed bool
}

// Change is a file that differs from its base.
type Change struct {
	Path       string
	Hash       string
	Size       int64
	ModifiedAt int64
}

// Scan is what a look at the vault found: files that changed, files that have another path and records whose file
// is gone.
type Scan struct {
	Changes  []Change
	Moves    []Move
	Removals []FileRecord
}

// Progress is how far a vault is synced: the bytes of its notes, those kept only on the server, and the files that wait
// to be sent or brought down.
type Progress struct {
	Syncing       bool
	SyncedBytes   uint64
	TotalBytes    uint64
	PendingFiles  int
	OnDemandFiles int
	OnDemandBytes uint64
}

// NewEmptyRecord returns the record of a file that has none.
func NewEmptyRecord() FileRecord {
	return FileRecord{FileID: nil, Path: "", BaseHash: "", HeadRev: nil, Size: 0, ModifiedAt: 0, Kind: "", BlobID: nil, BlobHash: nil, BlobSize: 0, SealedKey: nil, Version: 0}
}

// UploadInput names the file to send in one body or in parts.
type UploadInput struct {
	Vault     domain.VaultID
	RemoteID  []byte
	Path      string
	Stat      domain.FileStat
	FileID    []byte
	ParentRev []byte
}

// UploadResult is what the revision of an uploaded file names.
type UploadResult struct {
	BlobID   []byte
	BlobHash [32]byte
	BlobSize uint64
	Key      [32]byte
}

// DownloadInput names the file to bring down. Baseline is the stat of the local file the download replaces, nil
// when the path must be free.
type DownloadInput struct {
	Vault    domain.VaultID
	RemoteID []byte
	FileID   []byte
	Path     string
	BlobID   []byte
	BlobHash []byte
	BlobSize uint64
	Key      [32]byte
	Hash     string
	Size     int64
	HeadRev  []byte
	Baseline *domain.FileStat
}

// Direction is which way removals go: sent to the server or applied in the vault.
type Direction string

const (
	// DirectionSend is the removal of files the person removed.
	DirectionSend Direction = "send"
	// DirectionApply is the removal of files another computer removed.
	DirectionApply Direction = "apply"
)

// Verdict is what the guard says of removals.
type Verdict int

const (
	// Go means the removals may go on.
	Go Verdict = iota + 1
	// Pause means the pass leaves the removals until the person answers.
	Pause
	// Keep means the person answered to keep the files: the removals are dropped.
	Keep
)

// Removal is a file a pass is about to remove on the server or in the vault. RevID is the revision of the
// removal for Direction apply.
type Removal struct {
	FileID   []byte `json:"fileId"`
	Path     string `json:"path"`
	BaseHash string `json:"baseHash"`
	RevID    []byte `json:"revId"`
}

// GuardInput is the removals a pass is about to make and the number of files it tracks.
type GuardInput struct {
	Vault      domain.VaultID
	Direction  Direction
	Candidates []Removal
	Tracked    int
}

// PausedRemovals is the removals of one vault that wait for an answer, kept in the store of the plugin.
type PausedRemovals struct {
	Direction Direction `json:"direction"`
	Files     []Removal `json:"files"`
	Tracked   int       `json:"tracked"`
	CreatedAt time.Time `json:"createdAt"`
}

// Choice is the answer of the person to paused removals.
type Choice string

const (
	// ChoiceRemove lets the removals go on.
	ChoiceRemove Choice = "remove"
	// ChoiceKeep drops the removals and keeps the files.
	ChoiceKeep Choice = "keep"
)

// Approval is the answer of the person to a pause, kept until the next pass over the vault takes it. It holds for the
// files the person was shown and for no others.
type Approval struct {
	Direction Direction `json:"direction"`
	Choice    Choice    `json:"choice"`
	Files     []Removal `json:"files"`
	GivenAt   time.Time `json:"givenAt"`
}

// URLMargin is how long before its expiry a presigned URL is no longer used for a new request.
const URLMargin = 5 * time.Minute

// BlobReservation identifies a blob and the URL for sending its body in one request, valid until ExpiresAt. A zero
// ExpiresAt means the server named no expiry.
type BlobReservation struct {
	ID        []byte
	URL       string
	Size      uint64
	ExpiresAt time.Time
}

// IsUsableAt reports whether a request started at now may still use the URL.
func (r BlobReservation) IsUsableAt(now time.Time) bool { return IsURLUsable(r.ExpiresAt, now) }

// IsURLUsable reports whether a request started at now may still use a presigned URL that expires at expiresAt. A
// zero expiresAt never expires.
func IsURLUsable(expiresAt, now time.Time) bool {
	return expiresAt.IsZero() || now.Add(URLMargin).Before(expiresAt)
}

// Upload is one reservation on the server: its blob, the size of its parts and the parts the server holds. URL is
// set for a body sent in one request, valid until ExpiresAt.
type Upload struct {
	Vault     []byte
	URL       string
	ExpiresAt time.Time
	Blob      []byte
	PartSize  int64
	PartCount int
	Done      []int
}

// UploadEntry is an upload of a big file that is not finished, kept between runs. Its key is sealed and its hash
// state is the state of the hash of ciphertext only.
type UploadEntry struct {
	Version         int    `json:"version,omitempty"`
	FileID          []byte `json:"fileId"`
	Path            string `json:"path"`
	PlainSize       int64  `json:"plainSize"`
	PlainHash       string `json:"plainHash"`
	MTime           int64  `json:"mtime"`
	ParentRev       []byte `json:"parentRev"`
	BlobID          []byte `json:"blobId"`
	PartSize        int64  `json:"partSize"`
	PartCount       int    `json:"partCount"`
	StoredSize      int64  `json:"storedSize"`
	Salt            []byte `json:"salt"`
	SealedKey       []byte `json:"sealedKey"`
	PartsDone       int    `json:"partsDone"`
	StoredHashState []byte `json:"storedHashState"`
}

// DownloadEntry is a download that is not finished, kept between runs. Its hash state is the state of the hash of
// the stored bytes, never of the plain ones.
type DownloadEntry struct {
	FileID          []byte `json:"fileId"`
	Path            string `json:"path"`
	BlobID          []byte `json:"blobId"`
	Header          []byte `json:"header"`
	NextChunk       uint64 `json:"nextChunk"`
	StoredHashState []byte `json:"storedHashState"`
	StagedName      string `json:"stagedName"`
	MetaHash        string `json:"metaHash"`
	HeadRev         []byte `json:"headRev"`
}

// WithoutUpload returns the entries without the upload of the file.
func WithoutUpload(entries []UploadEntry, fileID []byte) []UploadEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e UploadEntry) bool { return bytes.Equal(e.FileID, fileID) })
}

// WithoutDownload returns the entries without the download of the file.
func WithoutDownload(entries []DownloadEntry, fileID []byte) []DownloadEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e DownloadEntry) bool { return bytes.Equal(e.FileID, fileID) })
}

var (
	// ErrUploadGone means the server has no such reservation any more.
	ErrUploadGone = errors.New("the upload does not exist on the sync server")
	// ErrIntegrity means the bytes the server sent are not the blob its revision names.
	ErrIntegrity = errors.New("a file from the sync server is damaged")
	// ErrBlobMissing means the server has no blob for a revision.
	ErrBlobMissing = errors.New("the server has no blob for a revision")
	// ErrBlobTooLarge means the size of a file exceeds what the blob cipher can seal.
	ErrBlobTooLarge = errors.New("the file is too large to seal")
	// ErrCannotOpenBlob means the file body does not open with the revision key.
	ErrCannotOpenBlob = errors.New("the file body cannot be opened")
)

// FileRecord is what this device knows of a synced file: the file on the server, where it is, the hash both
// computers last agreed on, the revision that is its head and what the head's blob is, so that a move can be
// sent without reading the file. SealedKey is the revision key of the head, sealed with the vault key. Version is the
// signed version of the head: a revision of the file below it is never taken.
type FileRecord struct {
	FileID     []byte `json:"fileId"`
	Path       string `json:"path"`
	BaseHash   string `json:"baseHash"`
	HeadRev    []byte `json:"headRev"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"mtime"`
	Kind       string `json:"kind"`
	BlobID     []byte `json:"blobId"`
	BlobHash   []byte `json:"blobHash"`
	BlobSize   uint64 `json:"blobSize"`
	SealedKey  []byte `json:"revKey"`
	Version    uint64 `json:"version"`
}

// MaxBlobLocations bounds each lookup of the locations of stored blobs.
const MaxBlobLocations = 100

// BlobLocation records the availability, address, and expiration of a stored blob.
type BlobLocation struct {
	BlobID    []byte
	IsFound   bool
	URL       string
	ExpiresAt time.Time
}

// LostBlobsError names blobs whose bodies are no longer in the server's store.
type LostBlobsError struct {
	IDs   [][]byte
	Cause error
}

func (e LostBlobsError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "the sync server lost the body of a file"
}

func (e LostBlobsError) Unwrap() error { return e.Cause }

// ErrUploadReservationsFull means unfinished uploads occupy the available reservations.
var ErrUploadReservationsFull = errors.New("too many unfinished uploads")

// ErrWriteNotAllowed means the sync server refused a write to the account.
var ErrWriteNotAllowed = errors.New("the sync server does not allow this write")

// ErrInvalidRevision means the sync server refused a batch of revisions as malformed. It does not name the revision,
// and a file id whose removal it pruned is refused unless the version continues from the pruned one, which no call reads.
var ErrInvalidRevision = errors.New("the sync server refused a revision as invalid")

// ErrTransferStalled means the server stopped sending a file.
var ErrTransferStalled = errors.New("the transfer of a blob stalled")

// QuotaExceededError says how many bytes the account has used and how many its plan allows.
type QuotaExceededError struct {
	Used  uint64
	Limit uint64
	Cause error
}

func (e QuotaExceededError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("the sync quota is exceeded: %d of %d bytes used", e.Used, e.Limit)
}
func (e QuotaExceededError) Unwrap() error { return e.Cause }

// AccountRestrictedError means the operator restricted the account to reading. It says nothing of the subscription.
type AccountRestrictedError struct {
	ReasonCode string
	Cause      error
}

func (e AccountRestrictedError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return "the sync account is restricted: " + e.ReasonCode
}
func (e AccountRestrictedError) Unwrap() error { return e.Cause }

// BlobNotReadyError names the position of a revision in its batch whose blob is not yet stored.
type BlobNotReadyError struct {
	Index uint32
	Cause error
}

func (e BlobNotReadyError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("the blob of revision %d is not uploaded", e.Index)
}
func (e BlobNotReadyError) Unwrap() error { return e.Cause }

const (
	statusRequestTimeout  = 408
	statusTooManyRequests = 429
	statusForbidden       = 403
	statusServerError     = 500
)

// StorageError is an answer of the blob storage to an upload outside 2xx: its HTTP status and its S3 error code,
// empty when the storage sent none.
type StorageError struct {
	Status int
	Code   string
	Cause  error
}

func (e StorageError) Error() string {
	if e.Cause != nil {
		return e.Cause.Error()
	}
	return fmt.Sprintf("the storage answered %d %s", e.Status, e.Code)
}

func (e StorageError) Unwrap() error { return e.Cause }

// IsTransient reports whether the same request may succeed later: a timeout, a throttle or a fault of the storage.
func (e StorageError) IsTransient() bool {
	return e.Status == statusRequestTimeout || e.Status == statusTooManyRequests || e.Status >= statusServerError
}

// IsAccessDenied reports whether the storage denied the signature of the URL, which it also does to an expired URL.
func (e StorageError) IsAccessDenied() bool { return e.Status == statusForbidden }

// IsRejectedByStorage reports whether err is an answer of the storage that a repeat of the same body gets again.
func IsRejectedByStorage(err error) bool {
	storageError, isStorage := errors.AsType[StorageError](err)
	return isStorage && !storageError.IsTransient()
}
