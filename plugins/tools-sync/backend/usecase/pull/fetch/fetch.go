// Package fetch makes the body of a revision ready to write into the vault.
package fetch

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Downloader stages the body of a file that is not a small note.
type Downloader interface {
	Execute(ctx context.Context, in transfer.DownloadInput) (string, error)
}

// Files writes into the files of the vault.
type Files interface {
	Write(ctx context.Context, path string, plain []byte, baseline *domain.FileStat) error
	Place(ctx context.Context, name, path, hash string, baseline *domain.FileStat) error
}

// Fetcher reads the bodies of the revisions of one remote vault.
type Fetcher struct {
	blobs     ports.BlobReader
	opener    ports.BlobOpener
	downloads Downloader
	files     Files
	vault     domain.VaultID
	remote    []byte
}

// New returns the fetcher of one pull: it reads a small note from blobs and stages any other file through downloads.
func New(blobs ports.BlobReader, opener ports.BlobOpener, downloads Downloader, files Files, vault domain.VaultID, remote []byte) *Fetcher {
	return &Fetcher{blobs: blobs, opener: opener, downloads: downloads, files: files, vault: vault, remote: remote}
}

// Prepare reads a small note whole or stages the download of any other file, and returns its writing.
func (f *Fetcher) Prepare(ctx context.Context, stored *note.StoredRevision, meta note.Meta) (transfer.Body, error) {
	rev := stored.Revision
	if meta.Kind == note.KindMarkdown && meta.Size <= note.SmallFileLimit {
		plain, err := f.fetch(ctx, rev, meta)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, baseline *domain.FileStat) error {
			return f.files.Write(ctx, meta.Path, plain, baseline)
		}, nil
	}
	in := transfer.DownloadInput{
		Vault: f.vault, RemoteID: f.remote, FileID: rev.FileID, Path: meta.Path, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size, HeadRev: stored.ID, Baseline: nil,
	}
	name, err := f.downloads.Execute(ctx, in)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, baseline *domain.FileStat) error {
		return f.files.Place(ctx, name, meta.Path, meta.Hash, baseline)
	}, nil
}

func (f *Fetcher) fetch(ctx context.Context, rev *note.Revision, meta note.Meta) ([]byte, error) {
	blob, err := f.blobs.GetBlob(ctx, f.remote, rev.BlobID)
	if errors.Is(err, transfer.ErrBlobMissing) {
		return nil, note.ErrNoBlob
	}
	if err != nil {
		return nil, err
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, f.opener.Open)
}
