// Package upload seals one file of any size and sends it to the sync server, in one body or in parts, and goes on
// from the parts the server holds after a break.
package upload

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// ErrFileChanged means the file changed while it was read; the pass tries it again later.
var ErrFileChanged = errors.New("the file changed while it was sent")

// Deps are what the use case needs. Sent, which counts the bytes sent for the progress of the vault, may be nil.
type Deps struct {
	Uploads ports.Uploads
	Cipher  ports.BlobEncoder
	Entries ports.UploadEntries
	Crypto  ports.Crypto
	Host    ports.Host
	Random  io.Reader
	Digests ports.Digests
	Sent    ports.TransferProgress
}

// UploadFile sends one file.
type UploadFile struct{ deps Deps }

// NewUploadFile returns the use case over the dependencies.
func NewUploadFile(deps Deps) *UploadFile { return &UploadFile{deps: deps} }

// Execute sends the file whole or in parts and returns what its revision names.
func (u *UploadFile) Execute(ctx context.Context, in transfer.UploadInput) (transfer.UploadResult, error) {
	return (&run{deps: u.deps, in: in, plain: nil}).execute(ctx)
}

// AddSentBytes counts bytes a pass over the vault sent in other bodies, such as those of a batch of small files, for
// the progress of the vault.
func (u *UploadFile) AddSentBytes(vault domain.VaultID, n int64) { u.deps.addSentBytes(vault, n) }

// FindNewFileID returns the id of a file never committed whose upload to the path is kept, or nil when there is none,
// so that a new file keeps one id, and one reservation, over every attempt to send it.
func (u *UploadFile) FindNewFileID(ctx context.Context, vault domain.VaultID, path string) ([]byte, error) {
	entries, err := u.deps.Entries.ReadUploads(ctx, vault)
	if err != nil {
		return nil, err
	}
	at := slices.IndexFunc(entries, func(e transfer.UploadEntry) bool { return e.Path == path && len(e.ParentRev) == 0 })
	if at < 0 {
		return nil, nil
	}
	return entries[at].FileID, nil
}

// Forget drops the kept state of the upload of a file once its revision is committed.
func (u *UploadFile) Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error {
	entries, err := u.deps.Entries.ReadUploads(ctx, vault)
	if err != nil {
		return err
	}
	kept := withoutFile(entries, fileID)
	if len(kept) == len(entries) {
		return nil
	}
	return u.deps.Entries.WriteUploads(ctx, vault, kept)
}

// Drop drops the kept upload of a file whose revision the server refused and frees its reservation.
func (u *UploadFile) Drop(ctx context.Context, vault domain.VaultID, remote, fileID []byte) error {
	entries, err := u.deps.Entries.ReadUploads(ctx, vault)
	if err != nil {
		return err
	}
	at := slices.IndexFunc(entries, func(e transfer.UploadEntry) bool { return bytes.Equal(e.FileID, fileID) })
	if at < 0 {
		return nil
	}
	if err := u.abort(ctx, remote, entries[at]); err != nil {
		return err
	}
	return u.deps.Entries.WriteUploads(ctx, vault, withoutFile(entries, fileID))
}

// DropNewFiles drops the kept upload of each file never committed whose path a file of the records holds, and frees
// its reservation unless the record is of that file, whose revision names the blob.
func (u *UploadFile) DropNewFiles(ctx context.Context, vault domain.VaultID, remote []byte, records []transfer.FileRecord) error {
	entries, err := u.deps.Entries.ReadUploads(ctx, vault)
	if err != nil {
		return err
	}
	kept := make([]transfer.UploadEntry, 0, len(entries))
	var failures []error
	for _, e := range entries {
		at := slices.IndexFunc(records, func(r transfer.FileRecord) bool { return r.Path == e.Path })
		if len(e.ParentRev) > 0 || at < 0 {
			kept = append(kept, e)
			continue
		}
		if bytes.Equal(records[at].FileID, e.FileID) {
			continue
		}
		if err := u.abort(ctx, remote, e); err != nil {
			failures = append(failures, err)
			kept = append(kept, e)
		}
	}
	if len(kept) < len(entries) {
		failures = append(failures, u.deps.Entries.WriteUploads(ctx, vault, kept))
	}
	return errors.Join(failures...)
}

func (u *UploadFile) abort(ctx context.Context, remote []byte, e transfer.UploadEntry) error {
	err := u.deps.Uploads.Abort(ctx, transfer.Upload{
		Vault: remote, URL: "", ExpiresAt: time.Time{}, Blob: e.BlobID, PartSize: e.PartSize, PartCount: e.PartCount, Done: nil,
	})
	if errors.Is(err, transfer.ErrUploadGone) {
		return nil
	}
	return err
}

// plainReader reads a file by ranges and ends with ErrFileChanged when its stat is not the one it began with.
type plainReader struct {
	read func(start, length int64) (host.ByteRange, error)
	stat domain.FileStat
	size int64
}

func (r *plainReader) ReadAt(p []byte, off int64) (int, error) {
	count := 0
	for count < len(p) && off+int64(count) < r.size {
		length := min(int64(len(p)-count), host.MaxReadBytes)
		got, err := r.read(off+int64(count), length)
		if err != nil {
			return count, err
		}
		if r.isChanged(got.Stat) {
			return count, ErrFileChanged
		}
		if len(got.Content) == 0 {
			return count, io.ErrUnexpectedEOF
		}
		count += copy(p[count:], got.Content)
	}
	if count < len(p) {
		return count, io.EOF
	}
	return count, nil
}

func (r *plainReader) isChanged(now domain.FileStat) bool {
	return now.Hash != r.stat.Hash || now.Size != r.stat.Size || !now.ModTime.Equal(r.stat.ModTime)
}

func (r *plainReader) check() error {
	got, err := r.read(0, 1)
	if err != nil {
		return err
	}
	if r.isChanged(got.Stat) {
		return ErrFileChanged
	}
	return nil
}

func isBig(storedSize int64) bool { return storedSize > note.BigFileLimit }

func isText(path string) bool { return note.GetKind(path) != note.KindBinary }

func readAll(r io.ReaderAt, size int64) ([]byte, error) {
	whole := make([]byte, size)
	n, err := r.ReadAt(whole, 0)
	if err != nil && (!errors.Is(err, io.EOF) || int64(n) != size) {
		return nil, err
	}
	return whole, nil
}
