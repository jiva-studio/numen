// Package fill downloads the blob of one absent file of a synced vault, in ranges or through the stager for a big file,
// and fills the file in the vault with it.
package fill

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// RangeSize is how many bytes one request of a download asks for.
const RangeSize = 1 << 20

var errHeld = errors.New("the file is already placed")

// State is the link and the records of the vault.
type State interface {
	ports.Links
	ports.Records
}

// Stager brings a file of more than the whole-file limit down chunk by chunk into a staged file of the store
// folder, and goes on from the chunk it reached after a break.
type Stager interface {
	Execute(ctx context.Context, in transfer.DownloadInput) (string, error)
	Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error
	// Hold keeps the staged file of the name in the vault from being swept until the returned function is called.
	Hold(vault domain.VaultID, name string) func()
}

// Deps are what the fill needs.
type Deps struct {
	Stage  Stager
	Opener ports.BlobOpener
	Blobs  ports.BlobReader
	Crypto ports.Crypto
	Host   ports.Host
	State  State
	Head   HeadReader
}

// HeadReader reads the head revision of an absent file and its metadata, opened with the keys of the vault or of the
// share it belongs to.
type HeadReader interface {
	Execute(ctx context.Context, file ports.AbsentHead, keys []vaultlink.VaultKey) (*note.Revision, note.Meta, error)
}

// Fill downloads the blob of an absent file and fills the file with it.
type Fill struct{ deps Deps }

// NewFill returns the fill over the dependencies.
func NewFill(deps Deps) *Fill { return &Fill{deps: deps} }

type target struct {
	id       domain.VaultID
	path     string
	remote   []byte
	record   transfer.FileRecord
	entry    host.AbsentFile
	progress ports.FetchCount
}

// Execute downloads the file at path of the vault and fills it, counting what came in progress. A file that is no longer
// absent and is present in the vault is not downloaded again. The head comes from the record that the pass which listed
// the file verified; the server is asked for it only when the record names another hash or no key, or the server no
// longer holds the blob of the record.
func (u *Fill) Execute(ctx context.Context, progress ports.FetchCount, id domain.VaultID, path string) error {
	t, keys, err := u.open(ctx, id, path)
	if errors.Is(err, errHeld) {
		return nil
	}
	if err != nil {
		return err
	}
	t.progress = progress
	progress.SetTotal(t.entry.Size)
	if rev, meta, isKept := u.readKeptHead(ctx, t); isKept {
		if err := u.fetchHead(ctx, t, rev, meta); !errors.Is(err, transfer.ErrBlobMissing) {
			return err
		}
	}
	file := ports.AbsentHead{Vault: t.id, Remote: t.remote, Path: t.path, FileID: t.record.FileID, Hash: t.entry.Hash}
	rev, meta, err := u.deps.Head.Execute(ctx, file, keys)
	if err != nil {
		return err
	}
	return u.fetchHead(ctx, t, rev, meta)
}

func (u *Fill) readKeptHead(ctx context.Context, t target) (*note.Revision, note.Meta, bool) {
	r := t.record
	if r.BaseHash != t.entry.Hash || len(r.BlobID) == 0 || len(r.BlobHash) == 0 || r.BlobSize == 0 || len(r.SealedKey) == 0 {
		return nil, note.Meta{}, false
	}
	key, err := u.deps.Crypto.OpenData(ctx, note.GetRecordKeyContext(t.remote, r.FileID), r.SealedKey)
	if err != nil || len(key) != 32 {
		return nil, note.Meta{}, false
	}
	rev := &note.Revision{
		VaultID: t.remote, FileID: r.FileID, ParentID: nil, BlobID: r.BlobID, BlobHash: r.BlobHash, BlobSize: r.BlobSize, EncryptedMeta: nil,
		PathHash: nil, ShareRootID: nil, IsDeleted: false, Epoch: 0, AuthorKey: nil, Signature: nil, FileVersion: r.Version,
	}
	return rev, note.Meta{Path: r.Path, Size: r.Size, MTime: r.ModifiedAt, Hash: r.BaseHash, Key: key, Kind: r.Kind}, true
}

func (u *Fill) fetchHead(ctx context.Context, t target, rev *note.Revision, meta note.Meta) error {
	if rev.BlobSize > note.BigFileLimit {
		defer u.deps.Stage.Hold(t.id, note.GetStoredName(t.record.FileID))()
		return u.runLarge(ctx, t, rev, meta)
	}
	defer u.deps.Stage.Hold(t.id, note.GetFetchPartName(rev.BlobID))()
	defer u.deps.Stage.Hold(t.id, note.GetFetchPlainName(t.record.FileID))()
	blob, err := u.readBlob(ctx, t, rev)
	if err != nil {
		return err
	}
	plain, err := note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, u.deps.Opener.Open)
	if err != nil {
		return u.dropPart(ctx, t, rev, err)
	}
	return u.place(ctx, t, rev, plain)
}

func (u *Fill) place(ctx context.Context, t target, rev *note.Revision, plain []byte) error {
	store := u.deps.Host.Store(t.id)
	name := note.GetFetchPlainName(t.record.FileID)
	if err := store.Write(ctx, name, plain); err != nil {
		return err
	}
	fillErr := u.deps.Host.GetAbsent(t.id).FillFile(ctx, t.path, name)
	err := errors.Join(fillErr, store.Delete(ctx, name))
	if fillErr == nil || errors.Is(fillErr, host.ErrHashMismatch) {
		return u.dropPart(ctx, t, rev, err)
	}
	return err
}

func (u *Fill) runLarge(ctx context.Context, t target, rev *note.Revision, meta note.Meta) error {
	t.progress.MarkStaged()
	in := transfer.DownloadInput{
		Vault: t.id, RemoteID: t.remote, FileID: t.record.FileID, Path: t.path, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size, HeadRev: nil, Baseline: nil, IsCounted: false,
	}
	name, err := u.deps.Stage.Execute(ctx, in)
	if errors.Is(err, transfer.ErrIntegrity) {
		return errors.Join(note.ErrCorruptBlob, err)
	}
	if err != nil {
		return err
	}
	fillErr := u.deps.Host.GetAbsent(t.id).FillFile(ctx, t.path, name)
	if fillErr != nil && !errors.Is(fillErr, host.ErrHashMismatch) {
		return fillErr
	}
	return errors.Join(fillErr, u.deps.Host.Store(t.id).Delete(ctx, name), u.deps.Stage.Forget(ctx, t.id, t.record.FileID))
}

func (u *Fill) open(ctx context.Context, id domain.VaultID, path string) (target, []vaultlink.VaultKey, error) {
	listed, err := u.deps.Host.GetAbsent(id).ListAbsentFiles(ctx)
	if err != nil {
		return target{}, nil, err
	}
	at := slices.IndexFunc(listed, func(one host.AbsentFile) bool { return one.Path == path })
	if at < 0 {
		return target{}, nil, u.checkHeld(ctx, id, path)
	}
	records, err := u.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return target{}, nil, err
	}
	recordAt := slices.IndexFunc(records, func(one transfer.FileRecord) bool { return one.Path == path })
	if recordAt < 0 {
		return target{}, nil, fmt.Errorf("download %s: %w", path, transfer.ErrNoRecord)
	}
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return target{}, nil, err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return target{}, nil, fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, u.deps.Crypto, link)
	if err != nil {
		return target{}, nil, err
	}
	return target{id: id, path: path, remote: remote, record: records[recordAt], entry: listed[at], progress: nil}, keys, nil
}

func (u *Fill) readBlob(ctx context.Context, t target, rev *note.Revision) (blob []byte, failure error) {
	size := checkedint.ClampUint64ToInt64(rev.BlobSize)
	if size <= 0 {
		return nil, fmt.Errorf("download %s: the blob has a size of %d bytes: %w", t.path, size, note.ErrCorruptBlob)
	}
	store := u.deps.Host.Store(t.id)
	name := note.GetFetchPartName(rev.BlobID)
	part, err := readKeptPart(ctx, store, name, size)
	if err != nil {
		return nil, err
	}
	t.progress.SetBytes(int64(len(part)))
	stream := &blobStream{blobs: u.deps.Blobs, remote: t.remote, blob: rev.BlobID, body: nil}
	defer func() { failure = errors.Join(failure, stream.close()) }()
	for int64(len(part)) < size {
		next, err := stream.read(ctx, int64(len(part)), min(RangeSize, size-int64(len(part))))
		if len(next) > 0 {
			part = append(part, next...)
			if err := store.Append(ctx, name, next); err != nil {
				return nil, err
			}
			t.progress.SetBytes(int64(len(part)))
		}
		switch {
		case err != nil && len(next) == 0:
			return nil, err
		case err == nil && len(next) == 0:
			return nil, fmt.Errorf("download %s: the server ended the blob at %d of %d bytes: %w", t.path, len(part), size, note.ErrCorruptBlob)
		}
	}
	return part, nil
}

func readKeptPart(ctx context.Context, store ports.Store, name string, size int64) ([]byte, error) {
	part, err := store.Read(ctx, name)
	if err != nil && !errors.Is(err, host.ErrNotExist) {
		return nil, err
	}
	if int64(len(part)) <= size {
		return part, nil
	}
	return nil, store.Delete(ctx, name)
}

func (u *Fill) dropPart(ctx context.Context, t target, rev *note.Revision, cause error) error {
	return errors.Join(cause, u.deps.Host.Store(t.id).Delete(ctx, note.GetFetchPartName(rev.BlobID)))
}

// blobStream reads a blob as one stream from the byte the download reached, and opens it again from the bytes it has
// only after a read that broke.
type blobStream struct {
	blobs  ports.BlobReader
	remote []byte
	blob   []byte
	body   io.ReadCloser
}

func (s *blobStream) read(ctx context.Context, from, length int64) ([]byte, error) {
	if s.body == nil {
		body, err := s.blobs.OpenBlob(ctx, s.remote, s.blob, from)
		if err != nil {
			return nil, err
		}
		s.body = body
	}
	next, err := io.ReadAll(io.LimitReader(s.body, length))
	if err != nil {
		err = errors.Join(err, s.close())
	}
	return next, err
}

func (s *blobStream) close() error {
	if s.body == nil {
		return nil
	}
	err := s.body.Close()
	s.body = nil
	return err
}

func (u *Fill) checkHeld(ctx context.Context, id domain.VaultID, path string) error {
	records, err := u.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(records, func(one transfer.FileRecord) bool { return one.Path == path }) {
		return fmt.Errorf("download %s: %w", path, transfer.ErrNotAbsent)
	}
	if _, err := u.deps.Host.GetFiles(id).StatFile(ctx, path); err != nil {
		return fmt.Errorf("download %s: %w", path, transfer.ErrNotAbsent)
	}
	return errHeld
}
