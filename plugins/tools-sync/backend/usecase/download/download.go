// Package download brings the body of one file of any size down from the sync server into the store folder of the
// plugin as a staged file, opening it chunk by chunk, and goes on from the chunk it reached after a break.
package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"slices"
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download/stagelock"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download/stream"
)

var (
	// ErrIntegrity means the bytes the server sent are not the blob its revision names.
	ErrIntegrity = transfer.ErrIntegrity
	// ErrBlobMissing means the server has no blob for a revision.
	ErrBlobMissing = transfer.ErrBlobMissing
)

const (
	stageSize = 1 << 20
)

// Deps are what the use case needs.
type Deps struct {
	Blobs   ports.BlobReader
	Cipher  ports.BlobDecoder
	Entries ports.DownloadEntries
	Records ports.Records
	Host    ports.Host
	Digests ports.Digests
}

// DownloadFile stages the body of a file.
type DownloadFile struct {
	deps   Deps
	locks  *stagelock.Locks
	stream *stream.Stage
}

// NewDownloadFile returns the use case over the dependencies.
func NewDownloadFile(deps Deps) *DownloadFile {
	locks := stagelock.NewLocks()
	staged := stream.NewStage(stream.Deps{Blobs: deps.Blobs, Cipher: deps.Cipher, Entries: deps.Entries, Digests: deps.Digests, Locks: locks})
	return &DownloadFile{deps: deps, locks: locks, stream: staged}
}

// Hold keeps Sweep from deleting the staged file of the name in the vault until the returned function is called.
func (u *DownloadFile) Hold(vault domain.VaultID, name string) func() { return u.locks.Hold(vault, name) }

// Execute brings the file down into a staged file of the store folder, checks it against the hash of its blob and
// its plain hash, and returns the name of the staged file.
func (u *DownloadFile) Execute(ctx context.Context, in transfer.DownloadInput) (string, error) {
	r := &run{locks: u.locks, deps: u.deps, in: in, name: note.GetStoredName(in.FileID), store: u.deps.Host.Store(in.Vault)}
	defer u.Hold(in.Vault, r.name)()
	var err error
	if in.BlobSize <= note.BigFileLimit {
		err = r.stageWhole(ctx)
	} else {
		err = u.stream.Execute(ctx, in, r.name, r.store)
	}
	if errors.Is(err, ErrIntegrity) || errors.Is(err, ErrBlobMissing) {
		return "", errors.Join(err, r.discard(ctx))
	}
	return r.name, err
}

// Forget drops the kept state of the download of a file once it is placed.
func (u *DownloadFile) Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error {
	defer u.locks.LockEntries(vault)()
	entries, err := u.deps.Entries.ReadDownloads(ctx, vault)
	if err != nil {
		return err
	}
	kept := transfer.WithoutDownload(entries, fileID)
	if len(kept) == len(entries) {
		return nil
	}
	return u.deps.Entries.WriteDownloads(ctx, vault, kept)
}

// Discard deletes the staged file of a download and its state.
func (u *DownloadFile) Discard(ctx context.Context, vault domain.VaultID, fileID []byte) error {
	r := &run{locks: u.locks, deps: u.deps, in: transfer.DownloadInput{
		Vault: vault, RemoteID: nil, FileID: fileID, Path: "", BlobID: nil, BlobHash: nil, BlobSize: 0, Key: [32]byte{}, Hash: "", Size: 0, HeadRev: nil, Baseline: nil,
	}, name: note.GetStoredName(fileID), store: u.deps.Host.Store(vault)}
	return r.discard(ctx)
}

// Sweep deletes the staged files of the vault that no kept download names. A file a fetch left is kept while a record
// of a file the vault still lists as absent names its blob, so that the next fetch goes on from it; every other file
// of a fetch is left over from a crash or from a file that is gone, unless a running fetch holds it.
func (u *DownloadFile) Sweep(ctx context.Context, vault domain.VaultID) error {
	store := u.deps.Host.Store(vault)
	files, err := store.List(ctx)
	if err != nil {
		return err
	}
	defer u.locks.LockEntries(vault)()
	entries, err := u.deps.Entries.ReadDownloads(ctx, vault)
	if err != nil {
		return err
	}
	keptFetches, failure := u.getKeptFetches(ctx, vault, files)
	isFetchKnown := failure == nil
	for _, file := range files {
		isStaged := strings.HasSuffix(file.Name, ".part") && !note.IsFetchName(file.Name)
		isNamed := slices.ContainsFunc(entries, func(e transfer.DownloadEntry) bool { return e.StagedName == file.Name })
		isFetch := isFetchKnown && note.IsFetchName(file.Name) && !keptFetches[file.Name]
		if (isStaged && !isNamed || isFetch) && !u.locks.IsHeld(vault, file.Name) {
			failure = errors.Join(failure, store.Delete(ctx, file.Name))
		}
	}
	return failure
}

func (u *DownloadFile) getKeptFetches(ctx context.Context, vault domain.VaultID, files []host.StoreFile) (map[string]bool, error) {
	kept := map[string]bool{}
	if !slices.ContainsFunc(files, func(file host.StoreFile) bool { return note.IsFetchName(file.Name) }) {
		return kept, nil
	}
	listed, err := u.deps.Host.GetAbsent(vault).ListAbsentFiles(ctx)
	if err != nil {
		return nil, err
	}
	records, err := u.deps.Records.ReadRecords(ctx, vault)
	if err != nil {
		return nil, err
	}
	for _, record := range records {
		if slices.ContainsFunc(listed, func(one host.AbsentFile) bool { return one.Path == record.Path }) {
			kept[note.GetFetchPartName(record.BlobID)] = true
		}
	}
	return kept, nil
}

type run struct {
	locks *stagelock.Locks
	deps  Deps
	in    transfer.DownloadInput
	name  string
	store ports.Store
}

func (r *run) discard(ctx context.Context) error {
	defer r.locks.LockEntries(r.in.Vault)()
	entries, err := r.deps.Entries.ReadDownloads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return errors.Join(r.store.Delete(ctx, r.name), r.deps.Entries.WriteDownloads(ctx, r.in.Vault, transfer.WithoutDownload(entries, r.in.FileID)))
}

func (r *run) stageWhole(ctx context.Context) error {
	blob, err := r.deps.Blobs.GetBlob(ctx, r.in.RemoteID, r.in.BlobID)
	if err != nil {
		return err
	}
	if sum := sha256.Sum256(blob); !bytes.Equal(sum[:], r.in.BlobHash) {
		return ErrIntegrity
	}
	plain, err := r.deps.Cipher.Open(r.in.Key, [16]byte(r.in.FileID), blob)
	if err != nil || note.Hash(plain) != r.in.Hash {
		return ErrIntegrity
	}
	if err := r.store.Delete(ctx, r.name); err != nil {
		return err
	}
	for start := 0; start == 0 || start < len(plain); start += stageSize {
		if err := r.store.Append(ctx, r.name, plain[start:min(start+stageSize, len(plain))]); err != nil {
			return err
		}
	}
	return nil
}
