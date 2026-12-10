package upload

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const uploadVersion = 2

const keyContext = "numen-sync/upload-key/v1"

type run struct {
	deps  Deps
	in    transfer.UploadInput
	plain *plainReader
}

func (r *run) execute(ctx context.Context) (transfer.UploadResult, error) {
	source := r.deps.Host.GetTransfers(r.in.Vault)
	r.plain = &plainReader{
		read: func(start, length int64) (host.ByteRange, error) {
			return source.ReadBytes(ctx, r.in.Path, start, length)
		},
		stat: r.in.Stat,
		size: r.in.Stat.Size,
	}
	key, salt, err := r.newSecrets()
	if err != nil {
		return transfer.UploadResult{}, err
	}
	sealer, err := r.deps.Cipher.NewSealer(key, [16]byte(r.in.FileID), salt, r.in.Stat.Size)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if !isBig(sealer.GetStoredSize()) {
		return r.sendWhole(ctx, key)
	}
	return r.sendParts(ctx, key, salt)
}

func (r *run) newSecrets() (key [32]byte, salt [16]byte, err error) {
	if _, err := r.deps.Random.Read(key[:]); err != nil {
		return key, salt, fmt.Errorf("make the key of a file: %w", err)
	}
	salt, err = r.deps.Cipher.GenerateSalt(r.deps.Random)
	return key, salt, err
}

func (r *run) sendWhole(ctx context.Context, key [32]byte) (transfer.UploadResult, error) {
	whole, err := readAll(r.plain, r.in.Stat.Size)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if note.Hash(whole) != r.in.Stat.Hash {
		return transfer.UploadResult{}, ErrFileChanged
	}
	if err := r.plain.check(); err != nil {
		return transfer.UploadResult{}, err
	}
	blob, err := r.deps.Cipher.Seal(r.deps.Random, key, [16]byte(r.in.FileID), whole, isText(r.in.Path))
	if err != nil {
		return transfer.UploadResult{}, err
	}
	up, err := r.deps.Uploads.Start(ctx, r.in.RemoteID, int64(len(blob)))
	if err != nil {
		return transfer.UploadResult{}, err
	}
	if err := r.deps.Uploads.PutPart(ctx, up, 1, blob); err != nil {
		return transfer.UploadResult{}, err
	}
	r.deps.addSentBytes(r.in.Vault, int64(len(blob)))
	if err := r.deps.Uploads.Finish(ctx, up); err != nil {
		return transfer.UploadResult{}, err
	}
	return transfer.UploadResult{BlobID: up.Blob, BlobHash: sha256.Sum256(blob), BlobSize: uint64(len(blob)), Key: key}, nil
}

// session is the upload of a big file in progress: its reservation, its key and what is sent of it.
type session struct {
	up     transfer.Upload
	entry  transfer.UploadEntry
	key    [32]byte
	sealer ports.StoredBlob
	hasher ports.Digest
	plain  *plainSource
}

func (r *run) sendParts(ctx context.Context, key [32]byte, salt [16]byte) (transfer.UploadResult, error) {
	if result, isFinished := finishSent(ctx, r.deps, r.in); isFinished {
		return result, nil
	}
	s, err := r.open(ctx, key, salt)
	if err != nil {
		return transfer.UploadResult{}, err
	}
	result, err := r.sendRest(ctx, s)
	if errors.Is(err, ErrFileChanged) {
		return transfer.UploadResult{}, errors.Join(err, r.drop(ctx, s))
	}
	return result, err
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

func isSameFile(e transfer.UploadEntry, stat domain.FileStat) bool {
	return e.PlainHash == stat.Hash && e.PlainSize == stat.Size && e.MTime == stat.ModTime.UnixNano()
}

func (r *run) resume(ctx context.Context, e transfer.UploadEntry) (*session, error) {
	up, err := r.deps.Uploads.Resume(ctx, r.in.RemoteID, e.BlobID)
	if err != nil {
		return nil, err
	}
	up.PartSize, up.PartCount = e.PartSize, e.PartCount
	if !isSameFile(e, r.in.Stat) || e.Version != uploadVersion {
		if err := r.deps.Uploads.Abort(ctx, up); err != nil {
			return nil, err
		}
		return nil, transfer.ErrUploadGone
	}
	opened, err := r.deps.Crypto.OpenData(ctx, getKeyContext(r.in), e.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("open the key of an upload: %w", err)
	}
	s := &session{
		up: up, entry: e, key: [32]byte(opened), sealer: nil, hasher: r.deps.Digests.Create(), plain: newPlainSource(r.plain, r.deps.Digests.Create()),
	}
	if s.sealer, err = r.deps.Cipher.NewSealer(s.key, [16]byte(r.in.FileID), [16]byte(e.Salt), e.PlainSize); err != nil {
		return nil, err
	}
	return s, nil
}

func getKeyContext(in transfer.UploadInput) []byte {
	return slices.Concat([]byte(keyContext), in.RemoteID, in.FileID)
}

func (r *run) removeEntry(ctx context.Context, gone transfer.UploadEntry) error {
	entries, err := r.deps.Entries.ReadUploads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return r.deps.Entries.WriteUploads(ctx, r.in.Vault, withoutFile(entries, gone.FileID))
}

func withoutFile(entries []transfer.UploadEntry, fileID []byte) []transfer.UploadEntry {
	return slices.DeleteFunc(slices.Clone(entries), func(e transfer.UploadEntry) bool { return bytes.Equal(e.FileID, fileID) })
}

func (r *run) start(ctx context.Context, entries []transfer.UploadEntry, key [32]byte, salt [16]byte) (*session, error) {
	sealer, err := r.deps.Cipher.NewSealer(key, [16]byte(r.in.FileID), salt, r.in.Stat.Size)
	if err != nil {
		return nil, err
	}
	sealed, err := r.deps.Crypto.SealData(ctx, getKeyContext(r.in), key[:])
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
		Plain: transfer.PlainProgress{HashState: nil, Hashed: 0, TailHash: nil},
	}
	if err := r.deps.Entries.WriteUploads(ctx, r.in.Vault, append(entries, entry)); err != nil {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		return nil, errors.Join(err, r.deps.Uploads.Abort(cleanup, up))
	}
	return &session{
		up: up, entry: entry, key: key, sealer: sealer, hasher: r.deps.Digests.Create(), plain: newPlainSource(r.plain, r.deps.Digests.Create()),
	}, nil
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
	return s.plain.restore(s.entry.Plain)
}

func (s *session) getPartLength(number int) int64 {
	return min(s.up.PartSize, s.sealer.GetStoredSize()-int64(number-1)*s.up.PartSize)
}

func (s *session) readPart(number int, buffer []byte) ([]byte, error) {
	if _, err := s.sealer.ReadStoredAt(buffer, int64(number-1)*s.up.PartSize, s.plain); err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	if _, err := s.hasher.Write(buffer); err != nil {
		return nil, fmt.Errorf("hash the stored bytes: %w", err)
	}
	return buffer, nil
}

func (r *run) sendRest(ctx context.Context, s *session) (transfer.UploadResult, error) {
	if err := s.restoreHash(); err != nil {
		return transfer.UploadResult{}, err
	}
	r.deps.addSentBytes(r.in.Vault, s.getPrefixLength(s.entry.PartsDone))
	if err := newFlight(s).send(ctx, r, s); err != nil {
		return transfer.UploadResult{}, err
	}
	if !s.plain.isWhole(r.in.Stat.Size, r.in.Stat.Hash) {
		return transfer.UploadResult{}, ErrFileChanged
	}
	if err := r.plain.check(); err != nil {
		return transfer.UploadResult{}, err
	}
	if err := r.deps.Uploads.Finish(ctx, s.up); err != nil {
		return transfer.UploadResult{}, err
	}
	return transfer.UploadResult{BlobID: s.up.Blob, BlobHash: [32]byte(s.hasher.Sum()), BlobSize: checkedint.ClampInt64ToUint64(s.sealer.GetStoredSize()), Key: s.key}, nil
}

func (s *session) getPrefixLength(parts int) int64 {
	return min(int64(parts)*s.up.PartSize, s.sealer.GetStoredSize())
}

func (r *run) keep(ctx context.Context, s *session, parts int, state partState) error {
	s.entry.PartsDone, s.entry.StoredHashState = parts, state.stored
	s.entry.Plain = state.plain
	entries, err := r.deps.Entries.ReadUploads(ctx, r.in.Vault)
	if err != nil {
		return err
	}
	return r.deps.Entries.WriteUploads(ctx, r.in.Vault, append(withoutFile(entries, s.entry.FileID), s.entry))
}

func (d Deps) addSentBytes(vault domain.VaultID, n int64) {
	if d.Sent != nil && n > 0 {
		d.Sent.AddMovedBytes(vault, n)
	}
}

func (r *run) drop(ctx context.Context, s *session) error {
	return errors.Join(r.deps.Uploads.Abort(ctx, s.up), r.removeEntry(ctx, s.entry))
}

func finishSent(ctx context.Context, deps Deps, in transfer.UploadInput) (transfer.UploadResult, bool) {
	none := transfer.UploadResult{BlobID: nil, BlobHash: [32]byte{}, BlobSize: 0, Key: [32]byte{}}
	entries, err := deps.Entries.ReadUploads(ctx, in.Vault)
	if err != nil {
		return none, false
	}
	at := slices.IndexFunc(entries, func(e transfer.UploadEntry) bool { return bytes.Equal(e.FileID, in.FileID) })
	if at < 0 {
		return none, false
	}
	e := entries[at]
	if e.PartCount == 0 || e.PartsDone < e.PartCount || !isSameFile(e, in.Stat) || e.Version != uploadVersion {
		return none, false
	}
	if _, err := deps.Uploads.Resume(ctx, in.RemoteID, e.BlobID); !errors.Is(err, transfer.ErrUploadGone) {
		return none, false
	}
	hasher := deps.Digests.Create()
	if hasher.Restore(e.StoredHashState) != nil {
		return none, false
	}
	opened, err := deps.Crypto.OpenData(ctx, getKeyContext(in), e.SealedKey)
	if err != nil || len(opened) != 32 {
		return none, false
	}
	up := transfer.Upload{Vault: in.RemoteID, URL: "", ExpiresAt: time.Time{}, Blob: e.BlobID, PartSize: e.PartSize, PartCount: e.PartCount, Done: nil}
	if deps.Uploads.Finish(ctx, up) != nil {
		return none, false
	}
	return transfer.UploadResult{BlobID: e.BlobID, BlobHash: [32]byte(hasher.Sum()), BlobSize: checkedint.ClampInt64ToUint64(e.StoredSize), Key: [32]byte(opened)}, true
}
