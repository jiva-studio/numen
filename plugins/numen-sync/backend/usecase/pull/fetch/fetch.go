// Package fetch makes the body of a revision ready to write into the vault, and brings the bodies of a page down
// several at once ahead of their writes.
package fetch

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Downloader stages the body of a file, one it reads itself or one already read whole, and counts the bytes the pass
// over a vault reads.
type Downloader interface {
	Execute(ctx context.Context, in transfer.DownloadInput) (string, error)
	StagePlain(ctx context.Context, vault domain.VaultID, fileID, plain []byte) (string, error)
	AddPendingBytes(vault domain.VaultID, n int64)
	AddMovedBytes(vault domain.VaultID, n int64)
}

// Files writes into the files of the vault.
type Files interface {
	Write(ctx context.Context, path string, plain []byte, baseline *domain.FileStat) error
	Place(ctx context.Context, name, path, hash string, baseline *domain.FileStat) error
}

// Deps are what the fetches of one pull read and stage the bodies with. Addresses, which locates the blobs of a page in
// one call, may be nil.
type Deps struct {
	Blobs     ports.BlobReader
	Opener    ports.BlobOpener
	Downloads Downloader
	Files     Files
	Addresses ports.BlobAddresses
}

// Fetcher reads the bodies of the revisions of one remote vault.
type Fetcher struct {
	deps   Deps
	vault  domain.VaultID
	remote []byte
	ahead  *queue
}

// New returns the fetcher of one pull: it reads a file up to note.SmallFileLimit whole and stages any other file
// through the downloads.
func New(deps Deps, vault domain.VaultID, remote []byte) *Fetcher {
	return &Fetcher{deps: deps, vault: vault, remote: remote, ahead: nil}
}

// Start brings the bodies of the heads down ahead of Prepare, in their order and several at once, and counts their
// bytes for the progress of the pass. It first asks for the addresses of all their blobs in one call. A body Start
// fetched and left out of Prepare is freed by Drop or Stop.
func (f *Fetcher) Start(ctx context.Context, heads []note.Head) {
	f.Stop()
	if len(heads) == 0 {
		return
	}
	blobs := make([][]byte, 0, len(heads))
	for _, head := range heads {
		blobs = append(blobs, head.Stored.Revision.BlobID)
		f.deps.Downloads.AddPendingBytes(f.vault, checkedint.ClampUint64ToInt64(head.Stored.Revision.BlobSize))
	}
	if f.deps.Addresses != nil {
		f.deps.Addresses.LocateBlobs(ctx, f.remote, blobs)
	}
	f.ahead = startQueue(ctx, heads, func(ctx context.Context, head note.Head) (transfer.Body, error) {
		return f.fetch(ctx, head.Stored, head.Meta, true)
	})
}

// Drop frees the body Start fetched for the revision and left out of Prepare.
func (f *Fetcher) Drop(stored *note.StoredRevision) {
	if f.ahead != nil {
		f.ahead.drop(stored)
	}
}

// Stop ends the fetches Start began and drops what they brought.
func (f *Fetcher) Stop() {
	if f.ahead != nil {
		f.ahead.stop()
		f.ahead = nil
	}
}

// Prepare returns the writing of the body of the revision: the one Start fetched, or one it reads or stages now.
func (f *Fetcher) Prepare(ctx context.Context, stored *note.StoredRevision, meta note.Meta) (transfer.Body, error) {
	if f.ahead != nil {
		if body, err, isQueued := f.ahead.take(ctx, stored); isQueued {
			return body, err
		}
	}
	return f.fetch(ctx, stored, meta, false)
}

func (f *Fetcher) fetch(ctx context.Context, stored *note.StoredRevision, meta note.Meta, isCounted bool) (transfer.Body, error) {
	rev := stored.Revision
	if meta.Size <= note.SmallFileLimit {
		return f.fetchWhole(ctx, rev, meta, isCounted)
	}
	in := transfer.DownloadInput{
		Vault: f.vault, RemoteID: f.remote, FileID: rev.FileID, Path: meta.Path, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size, HeadRev: stored.ID, Baseline: nil, IsCounted: isCounted,
	}
	name, err := f.deps.Downloads.Execute(ctx, in)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, filePath string, baseline *domain.FileStat) error {
		return f.deps.Files.Place(ctx, name, filePath, meta.Hash, baseline)
	}, nil
}

func (f *Fetcher) fetchWhole(ctx context.Context, rev *note.Revision, meta note.Meta, isCounted bool) (transfer.Body, error) {
	plain, err := f.readWhole(ctx, rev, meta, isCounted)
	if errors.Is(err, note.ErrCorruptBlob) && meta.Kind != note.KindMarkdown {
		return nil, fmt.Errorf("%w: %w", transfer.ErrIntegrity, err)
	}
	if err != nil {
		return nil, err
	}
	if meta.Kind == note.KindMarkdown {
		return func(ctx context.Context, filePath string, baseline *domain.FileStat) error {
			return f.deps.Files.Write(ctx, filePath, plain, baseline)
		}, nil
	}
	return func(ctx context.Context, filePath string, baseline *domain.FileStat) error {
		name, err := f.deps.Downloads.StagePlain(ctx, f.vault, rev.FileID, plain)
		if err != nil {
			return err
		}
		return f.deps.Files.Place(ctx, name, filePath, meta.Hash, baseline)
	}, nil
}

func (f *Fetcher) readWhole(ctx context.Context, rev *note.Revision, meta note.Meta, isCounted bool) ([]byte, error) {
	blob, err := f.deps.Blobs.GetBlobPart(ctx, f.remote, rev.BlobID, 0, checkedint.ClampUint64ToInt64(rev.BlobSize))
	if errors.Is(err, transfer.ErrBlobMissing) {
		return nil, note.ErrNoBlob
	}
	if err != nil {
		return nil, err
	}
	if isCounted {
		f.deps.Downloads.AddMovedBytes(f.vault, int64(len(blob)))
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, f.deps.Opener.Open)
}
