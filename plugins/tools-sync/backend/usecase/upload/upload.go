// Package upload seals one file of any size and sends it to the sync server, in one body or in parts, and goes on
// from the parts the server holds after a break.
package upload

import (
	"context"
	"errors"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/upload/parts"
)

// ErrFileChanged means the file changed while it was read; the pass tries it again later.
var ErrFileChanged = parts.ErrFileChanged

// Deps are what the use case needs.
type Deps struct {
	Uploads ports.Uploads
	Cipher  ports.BlobEncoder
	Entries ports.UploadEntries
	Crypto  ports.Crypto
	Host    ports.Host
	Random  io.Reader
	Digests ports.Digests
}

// UploadFile sends one file.
type UploadFile struct {
	deps  Deps
	parts *parts.SendParts
}

// NewUploadFile returns the use case over the dependencies.
func NewUploadFile(deps Deps) *UploadFile {
	sent := parts.NewSendParts(parts.Deps{Uploads: deps.Uploads, Cipher: deps.Cipher, Entries: deps.Entries, Crypto: deps.Crypto, Digests: deps.Digests})
	return &UploadFile{deps: deps, parts: sent}
}

// Execute sends the file whole or in parts and returns what its revision names.
func (u *UploadFile) Execute(ctx context.Context, in transfer.UploadInput) (transfer.UploadResult, error) {
	return (&run{deps: u.deps, parts: u.parts, in: in, plain: nil}).execute(ctx)
}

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
	kept := transfer.WithoutUpload(entries, fileID)
	if len(kept) == len(entries) {
		return nil
	}
	return u.deps.Entries.WriteUploads(ctx, vault, kept)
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
