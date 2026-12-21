// Package serverheads reads the heads of the files of a synced vault from the pages the server holds, and the
// restore epoch the server answered with.
package serverheads

import (
	"bytes"
	"context"
	"errors"
	"sort"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// ErrEpochMoved means the server announced another restore while the pages of a vault were read.
var ErrEpochMoved = errors.New("the sync server announced another restore while its notes were read")

// Deps are what reading the heads needs.
type Deps struct {
	Identity       ports.Identity
	Chain          ports.Chain
	Revisions      ports.RevisionReader
	RevisionFormat note.RevisionFormat
	Metas          ports.Metas
}

// Reader reads the heads of the files of a vault from the pages of the server.
type Reader struct{ deps Deps }

// NewReader returns the reader over the dependencies.
func NewReader(deps Deps) *Reader { return &Reader{deps: deps} }

// Read reads every page of the vault from the first revision. A revision that does not verify drops the head of
// its file, and a restore announced while the pages are read fails the read.
func (r *Reader) Read(ctx context.Context, vault transfer.Vault) (domain.ServerHeads, error) {
	authors, err := readAuthors(ctx, r.deps.Identity, r.deps.Chain)
	if err != nil {
		return domain.ServerHeads{}, err
	}
	found := domain.ServerHeads{ByFile: map[string]domain.Head{}, Blobs: map[string][]byte{}, EpochID: nil}
	var since uint64
	for pages, isFirst := 1, true; ; pages, isFirst = pages+1, false {
		page, err := r.deps.Revisions.GetPage(ctx, vault.ID, since, 0)
		if err != nil {
			return domain.ServerHeads{}, err
		}
		if isFirst {
			found.EpochID = page.RestoreEpochID
		} else if !bytes.Equal(found.EpochID, page.RestoreEpochID) {
			return domain.ServerHeads{}, ErrEpochMoved
		}
		addHeads(found, vault, authors, page.Changes, r.deps.RevisionFormat, r.deps.Metas)
		if err := r.deps.RevisionFormat.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return domain.ServerHeads{}, err
		}
		since = page.NextSeq
		if !page.HasMore {
			return found, nil
		}
	}
}

func addHeads(found domain.ServerHeads, vault transfer.Vault, authors trust.Authors, changes []*note.StoredRevision, format note.RevisionFormat, metas ports.Metas) {
	for _, stored := range changes {
		if note.CheckStoredRevision(stored, vault.ID, authors.IsTrusted, format) != nil {
			delete(found.ByFile, string(stored.GetFileID()))
			delete(found.Blobs, string(stored.GetFileID()))
			continue
		}
		rev := stored.Revision
		head := domain.Head{
			FileID: rev.FileID, Rev: stored.ID, ParentRev: rev.ParentID, Version: rev.FileVersion, Hash: "", Path: "",
			IsDeleted: rev.IsDeleted, IsBlobMissing: false, IsUnreadable: !rev.IsDeleted,
		}
		if key, isKnown := vault.GetKey(rev.Epoch); isKnown && !rev.IsDeleted {
			if meta, err := note.OpenStoredRevision(key, stored, vault.ID, authors.IsTrusted, format, metas); err == nil {
				head.Hash, head.Path, head.IsUnreadable = meta.Hash, meta.Path, false
			}
		}
		found.ByFile[string(rev.FileID)] = head
		if !rev.IsDeleted {
			found.Blobs[string(rev.FileID)] = rev.BlobID
		}
	}
}

func readAuthors(ctx context.Context, device ports.Identity, chain ports.Chain) (trust.Authors, error) {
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

// ListVaultHeads lists the heads of the live files of a synced vault the way a recovery reads them.
type ListVaultHeads struct{ reader *Reader }

// NewListVaultHeads returns the use case over the dependencies.
func NewListVaultHeads(deps Deps) *ListVaultHeads {
	return &ListVaultHeads{reader: NewReader(deps)}
}

// Execute reads every page of the vault from the first revision and returns the live files whose revision verified and
// whose path could be opened with a key of the vault, by path.
func (u *ListVaultHeads) Execute(ctx context.Context, vault transfer.Vault) ([]domain.Head, error) {
	found, err := u.reader.Read(ctx, vault)
	if err != nil {
		return nil, err
	}
	live := make([]domain.Head, 0, len(found.ByFile))
	for _, head := range found.ByFile {
		if !head.IsDeleted && head.Path != "" {
			live = append(live, head)
		}
	}
	sort.Slice(live, func(i, j int) bool { return live[i].Path < live[j].Path })
	return live, nil
}
