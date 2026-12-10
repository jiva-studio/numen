package ports

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Uploads is one way to upload: a body that fits one request is one part of one.
type Uploads interface {
	Start(ctx context.Context, vault []byte, storedSize int64) (transfer.Upload, error)
	Resume(ctx context.Context, vault, blob []byte) (transfer.Upload, error)
	PutPart(ctx context.Context, up transfer.Upload, number int, body []byte) error
	Finish(ctx context.Context, up transfer.Upload) error
	Abort(ctx context.Context, up transfer.Upload) error
}

// UploadEntries keeps the unfinished uploads of each vault.
type UploadEntries interface {
	ReadUploads(ctx context.Context, id domain.VaultID) ([]transfer.UploadEntry, error)
	WriteUploads(ctx context.Context, id domain.VaultID, entries []transfer.UploadEntry) error
}

// TransferProgress counts, in memory, the bytes of the files the pass over a vault moves, sent and brought down: those
// it has to move and those moved so far. The counts end with the pass.
type TransferProgress interface {
	AddPendingBytes(id domain.VaultID, n int64)
	AddMovedBytes(id domain.VaultID, n int64)
	// GetMovedBytes returns the bytes moved and the bytes to move; pending is 0 when no pass moves files.
	GetMovedBytes(id domain.VaultID) (moved, pending int64)
}

// Digest is the running hash of the stored bytes of a blob: it takes bytes, gives the sum so far, and saves its state
// so a later run can restore it and go on.
type Digest interface {
	Write(p []byte) (int, error)
	Sum() []byte
	Save() ([]byte, error)
	Restore(state []byte) error
}

// Digests makes the digests of the blobs.
type Digests interface {
	Create() Digest
}

// BlobReader reads the blobs on the server.
type BlobReader interface {
	// GetBlob returns a whole blob of up to note.BigFileLimit bytes.
	GetBlob(ctx context.Context, vault, blob []byte) ([]byte, error)
	// OpenBlob streams the blob from the byte from; the caller closes it.
	OpenBlob(ctx context.Context, vault, blob []byte, from int64) (io.ReadCloser, error)
}

// BlobParts reads a blob on the server part by part, so that several parts of one blob come at once.
type BlobParts interface {
	// GetBlobPart returns the size bytes of the blob from the byte from.
	GetBlobPart(ctx context.Context, vault, blob []byte, from, size int64) ([]byte, error)
}

// BlobAddresses asks the server for the download addresses of many blobs in one call, so that reading each of them
// does not ask again. A blob it could not locate is located when it is read.
type BlobAddresses interface {
	LocateBlobs(ctx context.Context, vault []byte, blobs [][]byte)
}

// PageBlobs reads blobs and locates the blobs of a page in one call.
type PageBlobs interface {
	BlobReader
	BlobAddresses
}

// DownloadEntries keeps the unfinished downloads of each vault.
type DownloadEntries interface {
	ReadDownloads(ctx context.Context, id domain.VaultID) ([]transfer.DownloadEntry, error)
	WriteDownloads(ctx context.Context, id domain.VaultID, entries []transfer.DownloadEntry) error
}

// PausedStore keeps the removals of each vault that wait for an answer, with the answer once it is given. ReadPending
// returns nil where nothing is pending. WritePending replaces the whole state in one write.
type PausedStore interface {
	ReadPending(ctx context.Context, id domain.VaultID) (*transfer.PausedRemovals, error)
	WritePending(ctx context.Context, id domain.VaultID, state transfer.PausedRemovals) error
	DeletePending(ctx context.Context, id domain.VaultID) error
}

// Device is the computer the plugin runs on.
type Device interface {
	GetName() string
}

// BlobLocations looks up download locations in a vault.
type BlobLocations interface {
	GetBlobLocations(ctx context.Context, vaultID []byte, blobIDs [][]byte) ([]transfer.BlobLocation, error)
}

// AbsentHead is an absent file whose head revision a download reads: its vault, the id of the vault on the server, and
// the hash the vault lists.
type AbsentHead struct {
	Vault  domain.VaultID
	Remote []byte
	Path   string
	FileID []byte
	Hash   string
}

// FetchProgress is how far a running download has come. A staged download is a large file that the stager brings
// down chunk by chunk, so its bytes are in the entries of the vault and not in Bytes.
type FetchProgress struct {
	Vault    domain.VaultID
	Bytes    int64
	Total    int64
	IsStaged bool
}

// FetchCount takes how far the download of an absent file has come.
type FetchCount interface {
	// SetBytes records the bytes that came.
	SetBytes(n int64)
	// SetTotal records the size of the file.
	SetTotal(n int64)
	// MarkStaged records that the stager brings the file down, so its bytes are counted in the entries of the vault.
	MarkStaged()
}
