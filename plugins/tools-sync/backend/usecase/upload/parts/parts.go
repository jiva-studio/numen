// Package parts sends a file too big for one body to the sync server in parts, keeps the parts the server holds, and goes
// on from them after a break.
package parts

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const uploadVersion = 1

const keyContext = "numen-sync/upload-key/v1"

// Deps are what the parts need.
type Deps struct {
	Uploads ports.Uploads
	Cipher  ports.BlobEncoder
	Entries ports.UploadEntries
	Crypto  ports.Crypto
	Digests ports.Digests
}

// SendParts sends one big file in parts.
type SendParts struct{ deps Deps }

// NewSendParts returns the sending over the dependencies.
func NewSendParts(deps Deps) *SendParts { return &SendParts{deps: deps} }

// Execute sends the file of the input, read from plain, sealed under the key and the salt, or under those of the kept
// upload of the file it goes on from, and returns what its revision names.
func (u *SendParts) Execute(ctx context.Context, in transfer.UploadInput, plain *PlainFile, key [32]byte, salt [16]byte) (transfer.UploadResult, error) {
	return (&run{deps: u.deps, in: in, plain: plain}).sendParts(ctx, key, salt)
}

type run struct {
	deps  Deps
	in    transfer.UploadInput
	plain *PlainFile
}

// session is the upload of a big file in progress: its reservation, its key and what is sent of it.
type session struct {
	up     transfer.Upload
	entry  transfer.UploadEntry
	key    [32]byte
	sealer ports.StoredBlob
	hasher ports.Digest
	source io.ReaderAt
}

func (r *run) sendParts(ctx context.Context, key [32]byte, salt [16]byte) (transfer.UploadResult, error) {
	s, err := r.open(ctx, key, salt)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	result, err := r.sendVerified(ctx, s)
	if errors.Is(err, ErrFileChanged) {
		return transfer.UploadResult{}, errors.Join(err, r.drop(ctx, s))
	}
	return result, err
}

func (r *run) sendVerified(ctx context.Context, s *session) (transfer.UploadResult, error) {
	source, err := verifySource(r.plain, r.in.Stat.Size, r.in.Stat.Hash)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	s.source = source
	if err := s.restoreHash(); err != nil {
		return transfer.UploadResult{}, err
	}
	return r.sendRest(ctx, s)
}

func (r *run) open(ctx context.Context, key [32]byte, salt [16]byte) (*session, error) {
	entries, err := r.deps.Entries.ReadUploads(ctx, r.in.Vault)
	if err != nil {
		return nil, err
	}
	if at := slices.IndexFunc(entries, func(e transfer.UploadEntry) bool { return bytes.Equal(e.FileID, r.in.FileID) }); at >= 0 {
		kept, err := r.resume(ctx, entries[at])
		if err == nil {
			return kept, nil
		}
		if !errors.Is(err, transfer.ErrUploadGone) {
			return nil, err
		}
		entries = slices.Delete(entries, at, at+1)
	}
	return r.start(ctx, entries, key, salt)
}

func (r *run) isSame(e transfer.UploadEntry) bool {
	return e.PlainHash == r.in.Stat.Hash && e.PlainSize == r.in.Stat.Size && e.MTime == r.in.Stat.ModTime.UnixNano()
}

func (r *run) resume(ctx context.Context, e transfer.UploadEntry) (*session, error) {
	up, err := r.deps.Uploads.Resume(ctx, r.in.RemoteID, e.BlobID)
	if err != nil {
		return nil, err
	}
	up.PartSize, up.PartCount = e.PartSize, e.PartCount
	if !r.isSame(e) || e.Version != uploadVersion {
		if err := r.deps.Uploads.Abort(ctx, up); err != nil {
			return nil, err
		}
		return nil, transfer.ErrUploadGone
	}
	opened, err := r.deps.Crypto.OpenData(ctx, r.getKeyContext(), e.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("open the key of an upload: %w", err)
	}
	s := &session{up: up, entry: e, key: [32]byte(opened), sealer: nil, hasher: r.deps.Digests.Create(), source: nil}
	if s.sealer, err = r.deps.Cipher.NewSealer(s.key, [16]byte(r.in.FileID), [16]byte(e.Salt), e.PlainSize); err != nil {
		return nil, err
	}
	return s, nil
}

func (r *run) getKeyContext() []byte {
	return slices.Concat([]byte(keyContext), r.in.RemoteID, r.in.FileID)
}

func (r *run) removeEntry(ctx context.Context, gone transfer.UploadEntry) error {
	entries, err := r.deps.Entries.ReadUploads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return r.deps.Entries.WriteUploads(ctx, r.in.Vault, transfer.WithoutUpload(entries, gone.FileID))
}

func (r *run) start(ctx context.Context, entries []transfer.UploadEntry, key [32]byte, salt [16]byte) (*session, error) {
	sealer, err := r.deps.Cipher.NewSealer(key, [16]byte(r.in.FileID), salt, r.in.Stat.Size)
	if err != nil {
		return nil, err
	}
	sealed, err := r.deps.Crypto.SealData(ctx, r.getKeyContext(), key[:])
	if err != nil {
		return nil, fmt.Errorf("seal the key of an upload: %w", err)
	}
	up, err := r.deps.Uploads.Start(ctx, r.in.RemoteID, sealer.GetStoredSize())
	if err != nil {
		return nil, err
	}
	entry := transfer.UploadEntry{
		FileID: r.in.FileID, Path: r.in.Path, PlainSize: r.in.Stat.Size, PlainHash: r.in.Stat.Hash, MTime: r.in.Stat.ModTime.UnixNano(),
		ParentRev: r.in.ParentRev, BlobID: up.Blob, PartSize: up.PartSize, PartCount: up.PartCount, StoredSize: sealer.GetStoredSize(),
		Version: uploadVersion, Salt: salt[:], SealedKey: sealed, PartsDone: 0, StoredHashState: nil,
	}
	if err := r.deps.Entries.WriteUploads(ctx, r.in.Vault, append(entries, entry)); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return nil, errors.Join(err, r.deps.Uploads.Abort(cleanup, up))
	}
	return &session{up: up, entry: entry, key: key, sealer: sealer, hasher: r.deps.Digests.Create(), source: nil}, nil
}

func (s *session) restoreHash() error {
	held := 0
	for slices.Contains(s.up.Done, held+1) {
		held++
	}
	if s.entry.PartsDone <= held {
		return s.unmarshalHash()
	}
	s.entry.PartsDone, s.entry.StoredHashState = 0, nil
	for number := 1; number <= held; number++ {
		if _, err := s.readPart(number, make([]byte, s.getPartLength(number))); err != nil {
			return err
		}
	}
	s.entry.PartsDone = held
	return nil
}

func (s *session) unmarshalHash() error {
	if s.entry.PartsDone == 0 {
		return nil
	}
	if err := s.hasher.Restore(s.entry.StoredHashState); err != nil {
		return fmt.Errorf("restore the hash of the stored bytes: %w", err)
	}
	return nil
}

func (s *session) getPartLength(number int) int64 {
	return min(s.up.PartSize, s.sealer.GetStoredSize()-int64(number-1)*s.up.PartSize)
}

func (s *session) readPart(number int, buffer []byte) ([]byte, error) {
	if _, err := s.sealer.ReadStoredAt(buffer, int64(number-1)*s.up.PartSize, s.source); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if _, err := s.hasher.Write(buffer); err != nil {
		return nil, fmt.Errorf("hash the stored bytes: %w", err)
	}
	return buffer, nil
}

func (r *run) sendRest(ctx context.Context, s *session) (transfer.UploadResult, error) {
	buffer := make([]byte, s.up.PartSize)
	for number := s.entry.PartsDone + 1; number <= s.up.PartCount; number++ {
		part, err := s.readPart(number, buffer[:s.getPartLength(number)])
		if err != nil {
			return transfer.UploadResult{}, err
		}
		if err := r.deps.Uploads.PutPart(ctx, s.up, number, part); err != nil {
			return transfer.UploadResult{}, err
		}
		if err := r.keep(ctx, s, number); err != nil {
			return transfer.UploadResult{}, err
		}
	}
	if err := r.plain.Check(); err != nil {
		return transfer.UploadResult{}, err
	}
	if err := r.deps.Uploads.Finish(ctx, s.up); err != nil {
		return transfer.UploadResult{}, err
	}
	return transfer.UploadResult{BlobID: s.up.Blob, BlobHash: [32]byte(s.hasher.Sum()), BlobSize: uint64(s.sealer.GetStoredSize()), Key: s.key}, nil
}

func (r *run) keep(ctx context.Context, s *session, number int) error {
	state, err := s.hasher.Save()
	if err != nil {
		return fmt.Errorf("keep the hash of the stored bytes: %w", err)
	}
	s.entry.PartsDone, s.entry.StoredHashState = number, state
	entries, err := r.deps.Entries.ReadUploads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return r.deps.Entries.WriteUploads(ctx, r.in.Vault, append(transfer.WithoutUpload(entries, s.entry.FileID), s.entry))
}

func (r *run) drop(ctx context.Context, s *session) error {
	return errors.Join(r.deps.Uploads.Abort(ctx, s.up), r.removeEntry(ctx, s.entry))
}
