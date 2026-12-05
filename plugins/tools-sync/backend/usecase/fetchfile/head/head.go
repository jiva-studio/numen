// Package head reads the head revision of a file of a synced vault from the server, checks that a trusted device wrote it,
// and opens its metadata.
package head

import (
	"bytes"
	"context"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// SharesReader reads the shares of a vault with the keys of their epochs.
type SharesReader interface {
	Execute(ctx context.Context, id domain.VaultID) ([]share.Root, error)
}

// Deps are what the read needs. Shares may be nil.
type Deps struct {
	Revisions ports.RevisionReader
	Format    note.RevisionFormat
	Metas     ports.Metas
	Shares    SharesReader
	Identity  ports.Identity
	Chain     ports.Chain
}

// ReadHead reads the head revision of a file.
type ReadHead struct{ deps Deps }

// NewReadHead returns the read over the dependencies.
func NewReadHead(deps Deps) *ReadHead { return &ReadHead{deps: deps} }

// Execute returns the head revision of the file and its metadata, opened with the keys of the vault or of the share it
// belongs to. It returns transfer.ErrHeadChanged when the head is deleted, does not open, or names another hash.
func (u *ReadHead) Execute(ctx context.Context, file ports.AbsentHead, keys []vaultlink.VaultKey) (*note.Revision, note.Meta, error) {
	authors, err := u.getAuthors(ctx)
	if err != nil {
		return nil, note.Meta{}, err
	}
	var since uint64
	for pages := 1; ; pages++ {
		page, err := u.deps.Revisions.GetPage(ctx, file.Remote, since, 0)
		if err != nil {
			return nil, note.Meta{}, err
		}
		if found, err := u.findHead(ctx, file, keys, authors, page.Changes); found.isFound || err != nil {
			return found.rev, found.meta, err
		}
		if !page.HasMore {
			return nil, note.Meta{}, fmt.Errorf("download %s: %w", file.Path, transfer.ErrHeadChanged)
		}
		if err := u.deps.Format.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return nil, note.Meta{}, err
		}
		since = page.NextSeq
	}
}

// headFound is the search of a page for the head of a file: whether the page holds it, and its revision and meta.
type headFound struct {
	rev     *note.Revision
	meta    note.Meta
	isFound bool
}

func (u *ReadHead) findHead(ctx context.Context, file ports.AbsentHead, keys []vaultlink.VaultKey, authors trust.Authors, changes []*note.StoredRevision) (headFound, error) {
	var none note.Meta
	for _, stored := range changes {
		if stored == nil || stored.Revision == nil {
			continue
		}
		rev := stored.Revision
		if !bytes.Equal(rev.FileID, file.FileID) || rev.IsDeleted {
			continue
		}
		if err := note.CheckStoredRevision(stored, file.Remote, authors.IsTrusted, u.deps.Format); err != nil {
			return headFound{rev: nil, meta: none, isFound: true}, fmt.Errorf("download %s: %w", file.Path, err)
		}
		meta, isOpen, err := u.openMeta(ctx, file.Vault, keys, rev)
		if err != nil {
			return headFound{rev: nil, meta: none, isFound: true}, err
		}
		if !isOpen || len(meta.Key) != 32 || meta.Hash != file.Hash {
			return headFound{rev: nil, meta: none, isFound: true}, fmt.Errorf("download %s: %w", file.Path, transfer.ErrHeadChanged)
		}
		return headFound{rev: rev, meta: meta, isFound: true}, nil
	}
	return headFound{rev: nil, meta: none, isFound: false}, nil
}

func (u *ReadHead) getAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := u.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (u *ReadHead) openSharedMeta(ctx context.Context, id domain.VaultID, rev *note.Revision) (note.Meta, bool, error) {
	if u.deps.Shares == nil {
		return note.Meta{}, false, nil
	}
	roots, err := u.deps.Shares.Execute(ctx, id)
	if err != nil {
		return note.Meta{}, false, err
	}
	root, isFound := share.FindRootByID(roots, rev.ShareRootID)
	if !isFound {
		return note.Meta{}, false, nil
	}
	key, isKnown := root.Keys.Get(rev.Epoch)
	if !isKnown {
		return note.Meta{}, false, nil
	}
	meta, err := u.deps.Metas.OpenShareMeta(key, root.ID, rev.FileID, rev.Epoch, rev.EncryptedMeta)
	return meta, err == nil, nil
}

func (u *ReadHead) openMeta(ctx context.Context, id domain.VaultID, keys []vaultlink.VaultKey, rev *note.Revision) (note.Meta, bool, error) {
	if len(rev.ShareRootID) > 0 {
		return u.openSharedMeta(ctx, id, rev)
	}
	at := slices.IndexFunc(keys, func(one vaultlink.VaultKey) bool { return one.Epoch == rev.Epoch && len(one.Key) == 32 })
	if at < 0 {
		return note.Meta{}, false, nil
	}
	meta, err := u.deps.Metas.OpenVaultMeta([32]byte(keys[at].Key), rev.VaultID, rev.FileID, rev.EncryptedMeta)
	return meta, err == nil, nil
}
