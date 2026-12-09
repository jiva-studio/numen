package download

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	chunkBufferSize = 1<<20 + 8
	// keepBytes and keepInterval are how often a download keeps its position: at the first whole chunk after this many
	// plain bytes or this long since it last kept it.
	keepBytes    = 32 << 20
	keepInterval = 2 * time.Second
)

var errUnparsedHeader = fmt.Errorf("%w: the stored header does not parse", ErrIntegrity)

// position is where a download stands: the chunks taken and the hash of the stored bytes of them. state is the
// marshaled hash after next chunks, so a break can keep the position of the last whole chunk. unsaved is the plain
// bytes read and not yet in the staged file, whole the length of them up to the last whole chunk, and keptAt when the
// position was last kept.
type position struct {
	header  []byte
	next    uint64
	hasher  ports.Digest
	state   []byte
	unsaved []byte
	whole   int
	keptAt  time.Time
}

// byteCounter counts the bytes a body gave and notes that it ended, to tell a body that ended early from a body that
// does not open. onRead, when set, takes the count of each read.
type byteCounter struct {
	source  io.Reader
	count   int64
	want    int64
	isEnded bool
	onRead  func(n int64)
}

func (c *byteCounter) Read(p []byte) (int, error) {
	n, err := c.source.Read(p)
	c.count += int64(n)
	if c.onRead != nil {
		c.onRead(int64(n))
	}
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
	r.deps.addMovedBytes(r.in, offset)
	body, err := r.deps.openBody(ctx, r.in, offset)
	if err != nil {
		return err
	}
	at.keptAt = r.deps.getNow()
	counter := &byteCounter{
		source: body, count: 0, want: checkedint.ClampUint64ToInt64(r.in.BlobSize) - offset, isEnded: false,
		onRead: func(n int64) { r.deps.addMovedBytes(r.in, n) },
	}
	err = r.stageBody(ctx, counter, at)
	return errors.Join(err, body.Close())
}

// openBody reads the blob from the offset in parts, several at once, or as one stream where no part reader is set.
func (d Deps) openBody(ctx context.Context, in transfer.DownloadInput, offset int64) (io.ReadCloser, error) {
	if d.Parts == nil {
		return d.Blobs.OpenBlob(ctx, in.RemoteID, in.BlobID, offset)
	}
	return newPartReader(ctx, d.Parts, in, offset), nil
}

func (r *run) findPosition(ctx context.Context) (*position, error) {
	defer r.lockEntries(r.in.Vault)()
	fresh := &position{header: nil, next: 0, hasher: r.deps.Digests.Create(), state: nil, unsaved: nil, whole: 0, keptAt: time.Time{}}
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
	return fresh, errors.Join(r.store.Delete(ctx, r.name), r.deps.Entries.WriteDownloads(ctx, r.in.Vault, withoutFile(entries, r.in.FileID)))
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
	return &position{
		header: slices.Clone(kept.Header), next: kept.NextChunk, hasher: hasher, state: kept.StoredHashState, unsaved: nil, whole: 0, keptAt: time.Time{},
	}, true, nil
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
		return body.getReadFailure(err)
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
			at.unsaved = append(at.unsaved, buffer[:n]...)
			total += int64(n)
			if advanceErr := r.advance(ctx, plain, at); advanceErr != nil {
				return advanceErr
			}
		}
		if errors.Is(err, io.EOF) {
			if appendErr := at.writeUnsaved(ctx, r.store, r.name, len(at.unsaved)); appendErr != nil {
				return appendErr
			}
			return r.finish(at, total)
		}
		if err != nil {
			return r.settleReadFailure(ctx, err, at, body)
		}
	}
}

func (r *run) settleReadFailure(ctx context.Context, err error, at *position, body *byteCounter) error {
	failure := body.getReadFailure(err)
	if errors.Is(failure, ErrIntegrity) {
		return failure
	}
	return errors.Join(failure, r.keepStarted(ctx, at))
}

func (c *byteCounter) getReadFailure(err error) error {
	if !errors.Is(err, transfer.ErrCannotOpenBlob) {
		return err
	}
	if c.isEnded && c.count < c.want {
		return fmt.Errorf("the sync server stopped sending the file: %w", io.ErrUnexpectedEOF)
	}
	return fmt.Errorf("%w: %w", ErrIntegrity, err)
}

func (r *run) finish(at *position, total int64) error {
	if !bytes.Equal(at.hasher.Sum(), r.in.BlobHash) || total != r.in.Size {
		return ErrIntegrity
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
	at.next, at.state, at.whole = plain.GetChunkIndex(), state, len(at.unsaved)
	if at.whole < keepBytes && r.deps.getNow().Sub(at.keptAt) < keepInterval {
		return nil
	}
	return r.keep(ctx, at)
}

func (r *run) keepStarted(ctx context.Context, at *position) error {
	if at.next == 0 {
		return nil
	}
	return r.keep(ctx, at)
}

// writeUnsaved appends the first n unsaved bytes to the staged file of the name.
func (at *position) writeUnsaved(ctx context.Context, store ports.Store, name string, n int) error {
	for start := 0; start < n; start += stageSize {
		if err := store.Append(ctx, name, at.unsaved[start:min(start+stageSize, n)]); err != nil {
			return err
		}
	}
	at.unsaved = append(at.unsaved[:0], at.unsaved[n:]...)
	at.whole = max(at.whole-n, 0)
	return nil
}

// keep puts the bytes of the whole chunks read into the staged file and keeps the position after them, so the staged
// file always ends where the kept position says.
func (r *run) keep(ctx context.Context, at *position) error {
	if err := at.writeUnsaved(ctx, r.store, r.name, at.whole); err != nil {
		return err
	}
	at.keptAt = r.deps.getNow()
	defer r.lockEntries(r.in.Vault)()
	entries, err := r.deps.Entries.ReadDownloads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	entry := transfer.DownloadEntry{
		FileID: r.in.FileID, Path: r.in.Path, BlobID: r.in.BlobID, Header: at.header, NextChunk: at.next,
		StoredHashState: at.state, StagedName: r.name, MetaHash: r.in.Hash, HeadRev: r.in.HeadRev,
	}
	return r.deps.Entries.WriteDownloads(ctx, r.in.Vault, append(withoutFile(entries, r.in.FileID), entry))
}
