// Package stream stages the body of a file too big to read whole chunk by chunk, keeps the chunk it reached, and goes on
// from it after a break.
package stream

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/download/stagelock"
)

const chunkBufferSize = 1<<20 + 8

var errUnparsedHeader = fmt.Errorf("%w: the stored header does not parse", transfer.ErrIntegrity)

// Deps are what the stage needs.
type Deps struct {
	Blobs   ports.BlobReader
	Cipher  ports.BlobDecoder
	Entries ports.DownloadEntries
	Digests ports.Digests
	Locks   *stagelock.Locks
}

// Stage brings a file down chunk by chunk into a staged file of the store folder.
type Stage struct{ deps Deps }

// NewStage returns the stage over the dependencies.
func NewStage(deps Deps) *Stage { return &Stage{deps: deps} }

// Execute stages the file of the input into the staged file of the name in the store, from the chunk a kept download
// reached, and checks it against the hash of its blob and its size.
func (s *Stage) Execute(ctx context.Context, in transfer.DownloadInput, name string, store ports.Store) error {
	return (&run{deps: s.deps, in: in, name: name, store: store}).stageStream(ctx)
}

type run struct {
	deps  Deps
	in    transfer.DownloadInput
	name  string
	store ports.Store
}

// position is where a download stands: the chunks taken and the hash of the stored bytes of them. state is the
// marshaled hash after next chunks, so a break can keep the position of the last whole chunk.
type position struct {
	header []byte
	next   uint64
	hasher ports.Digest
	state  []byte
}

// byteCounter counts the bytes a body gave and notes that it ended, to tell a body that ended early from a body that
// does not open.
type byteCounter struct {
	source  io.Reader
	count   int64
	want    int64
	isEnded bool
}

func (c *byteCounter) Read(p []byte) (int, error) {
	n, err := c.source.Read(p)
	c.count += int64(n)
	c.isEnded = c.isEnded || err != nil
	return n, err
}

func (r *run) stageStream(ctx context.Context) error {
	at, err := r.findPosition(ctx)
	if err != nil {
		return err
	}
	offset, _, isValid := r.deps.Cipher.GetBlobOffsets(at.header, at.next)
	if !isValid {
		return errUnparsedHeader
	}
	body, err := r.deps.Blobs.OpenBlob(ctx, r.in.RemoteID, r.in.BlobID, offset)
	if err != nil {
		return err
	}
	err = r.stageBody(ctx, &byteCounter{source: body, count: 0, want: int64(r.in.BlobSize) - offset, isEnded: false}, at)
	return errors.Join(err, body.Close())
}

func (r *run) findPosition(ctx context.Context) (*position, error) {
	defer r.deps.Locks.LockEntries(r.in.Vault)()
	fresh := &position{header: nil, next: 0, hasher: r.deps.Digests.Create(), state: nil}
	entries, err := r.deps.Entries.ReadDownloads(ctx, r.in.Vault)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(entries, func(e transfer.DownloadEntry) bool { return bytes.Equal(e.FileID, r.in.FileID) })
	if at < 0 {
		return fresh, r.store.Delete(ctx, r.name)
	}
	restored, isUsable, err := r.restore(ctx, entries[at])
	if err != nil {
		return nil, err
	}
	if isUsable {
		return restored, nil
	}
	return fresh, errors.Join(r.store.Delete(ctx, r.name), r.deps.Entries.WriteDownloads(ctx, r.in.Vault, transfer.WithoutDownload(entries, r.in.FileID)))
}

func (r *run) restore(ctx context.Context, kept transfer.DownloadEntry) (*position, bool, error) {
	if !bytes.Equal(kept.BlobID, r.in.BlobID) || kept.MetaHash != r.in.Hash || kept.NextChunk == 0 {
		return nil, false, nil
	}
	_, wantSize, isValid := r.deps.Cipher.GetBlobOffsets(kept.Header, kept.NextChunk)
	if !isValid {
		return nil, false, nil
	}
	files, err := r.store.List(ctx)
	if err != nil {
		return nil, false, err
	}
	staged := slices.IndexFunc(files, func(f host.StoreFile) bool { return f.Name == kept.StagedName })
	if staged < 0 || files[staged].Size != wantSize {
		return nil, false, nil
	}
	hasher := r.deps.Digests.Create()
	restored := hasher.Restore(kept.StoredHashState) == nil
	if !restored {
		return nil, false, nil
	}
	return &position{header: slices.Clone(kept.Header), next: kept.NextChunk, hasher: hasher, state: kept.StoredHashState}, true, nil
}

func (r *run) stageBody(ctx context.Context, body *byteCounter, at *position) error {
	var plain ports.PlainBlob
	var err error
	if at.next == 0 {
		plain, err = r.deps.Cipher.OpenStream(r.in.Key, [16]byte(r.in.FileID), body)
	} else {
		plain, err = r.deps.Cipher.OpenStreamFrom(r.in.Key, [16]byte(r.in.FileID), at.header, at.next, r.in.Size, body)
	}
	if err != nil {
		return r.getReadFailure(err, body)
	}
	if at.next == 0 {
		at.header = plain.GetHeader()
		if _, err := at.hasher.Write(at.header); err != nil {
			return fmt.Errorf("hash the stored bytes: %w", err)
		}
	}
	plain.SetStoredSink(at.hasher)
	return r.copyChunks(ctx, plain, at, body)
}

func (r *run) copyChunks(ctx context.Context, plain ports.PlainBlob, at *position, body *byteCounter) error {
	buffer := make([]byte, chunkBufferSize)
	_, total, isValid := r.deps.Cipher.GetBlobOffsets(at.header, at.next)
	if !isValid {
		return errUnparsedHeader
	}
	for {
		n, err := plain.Read(buffer)
		if n > 0 {
			if appendErr := r.store.Append(ctx, r.name, buffer[:n]); appendErr != nil {
				return appendErr
			}
			total += int64(n)
			if advanceErr := r.advance(ctx, plain, at); advanceErr != nil {
				return advanceErr
			}
		}
		if errors.Is(err, io.EOF) {
			return r.finish(at, total)
		}
		if err != nil {
			return r.settleReadFailure(ctx, err, at, body)
		}
	}
}

func (r *run) settleReadFailure(ctx context.Context, err error, at *position, body *byteCounter) error {
	failure := r.getReadFailure(err, body)
	if errors.Is(failure, transfer.ErrIntegrity) {
		return failure
	}
	return errors.Join(failure, r.keepStarted(ctx, at))
}

func (r *run) getReadFailure(err error, body *byteCounter) error {
	if !errors.Is(err, transfer.ErrCannotOpenBlob) {
		return err
	}
	if body.isEnded && body.count < body.want {
		return fmt.Errorf("the sync server stopped sending the file: %w", io.ErrUnexpectedEOF)
	}
	return fmt.Errorf("%w: %w", transfer.ErrIntegrity, err)
}

func (r *run) finish(at *position, total int64) error {
	if !bytes.Equal(at.hasher.Sum(), r.in.BlobHash) || total != r.in.Size {
		return transfer.ErrIntegrity
	}
	return nil
}

func (r *run) advance(ctx context.Context, plain ports.PlainBlob, at *position) error {
	if !plain.IsAtChunkBoundary() {
		return nil
	}
	state, err := at.hasher.Save()
	if err != nil {
		return fmt.Errorf("keep the hash of the stored bytes: %w", err)
	}
	at.next, at.state = plain.GetChunkIndex(), state
	return r.keep(ctx, at)
}

func (r *run) keepStarted(ctx context.Context, at *position) error {
	if at.next == 0 {
		return nil
	}
	return r.keep(ctx, at)
}

func (r *run) keep(ctx context.Context, at *position) error {
	defer r.deps.Locks.LockEntries(r.in.Vault)()
	entries, err := r.deps.Entries.ReadDownloads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	entry := transfer.DownloadEntry{
		FileID: r.in.FileID, Path: r.in.Path, BlobID: r.in.BlobID, Header: at.header, NextChunk: at.next,
		StoredHashState: at.state, StagedName: r.name, MetaHash: r.in.Hash, HeadRev: r.in.HeadRev,
	}
	return r.deps.Entries.WriteDownloads(ctx, r.in.Vault, append(transfer.WithoutDownload(entries, r.in.FileID), entry))
}
