// Package serverheads reads the heads of the files of a synced vault from the pages the server holds, and the
// restore epoch the server answered with.
package serverheads

import (
	"bytes"
	"context"
	"errors"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

var errEpochMoved = errors.New("the sync server announced another restore while its notes were read")

// Deps are what reading the heads needs.
type Deps struct {
	Identity       ports.Identity
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	RevisionFormat note.RevisionFormat
}

// Heads is the heads of the files of a vault as the server holds them, by file id, the blob of the head of each
// live file, and the epoch id the server answered with.
type Heads struct {
	ByFile  map[string]domain.Head
	Blobs   map[string][]byte
	EpochID []byte
}

// Reader reads the heads of the files of a vault from the pages of the server.
type Reader struct{ deps Deps }

// NewReader returns the reader over the dependencies.
func NewReader(deps Deps) Reader { return Reader{deps: deps} }

// Read reads every page of the vault from the first revision. A revision that does not verify drops the head of
// its file, and a restore announced while the pages are read fails the read.
func (r Reader) Read(ctx context.Context, vault transfer.Vault) (Heads, error) {
	authors, err := ReadAuthors(ctx, r.deps.Identity, r.deps.Chain)
	if err != nil {
		return Heads{}, err
	}
	remote := vault.ID
	found := Heads{ByFile: map[string]domain.Head{}, Blobs: map[string][]byte{}, EpochID: nil}
	var since uint64
	for pages, isFirst := 1, true; ; pages, isFirst = pages+1, false {
		page, err := r.deps.Revisions.GetPage(ctx, remote, since, 0)
		if err != nil {
			return Heads{}, err
		}
		if isFirst {
			found.EpochID = page.RestoreEpochID
		} else if !bytes.Equal(found.EpochID, page.RestoreEpochID) {
			return Heads{}, errEpochMoved
		}
		found.add(vault, authors, page.Changes, r.deps.RevisionFormat)
		if err := r.deps.RevisionFormat.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return Heads{}, err
		}
		since = page.NextSeq
		if !page.HasMore {
			return found, nil
		}
	}
}

func (h Heads) add(vault transfer.Vault, authors trust.Authors, changes []*note.StoredRevision, format note.RevisionFormat) {
	for _, stored := range changes {
		if note.CheckStoredRevision(stored, vault.ID, authors.IsTrusted, format) != nil {
			delete(h.ByFile, string(stored.GetFileID()))
			delete(h.Blobs, string(stored.GetFileID()))
			continue
		}
		rev := stored.Revision
		head := domain.Head{
			FileID: rev.FileID, Rev: stored.ID, ParentRev: rev.ParentID, Version: rev.FileVersion, Hash: "", Path: "",
			IsDeleted: rev.IsDeleted, IsBlobMissing: false,
		}
		if key, isKnown := vault.GetKey(rev.Epoch); isKnown && !rev.IsDeleted {
			if meta, err := note.OpenStoredRevision(key, stored, vault.ID, authors.IsTrusted, format); err == nil {
				head.Hash, head.Path = meta.Hash, meta.Path
			}
		}
		h.ByFile[string(rev.FileID)] = head
		if !rev.IsDeleted {
			h.Blobs[string(rev.FileID)] = rev.BlobID
		}
	}
}

// ReadAuthors returns the keys the account chain of this device and the chain the server stores trust.
func ReadAuthors(ctx context.Context, device ports.Identity, chain ports.Chain) (trust.Authors, error) {
	own, err := device.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}
