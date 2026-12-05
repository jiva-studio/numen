// Package rewrap rewraps the files under a shared folder: each gets a share revision sealed with the key of the share.
package rewrap

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

const (
	maxTries  = 3
	batchSize = 100
)

var errUnknownKind = errors.New("the server refused a rewrap with a conflict that has no answer")

// Deps are what rewrapping the files of a share needs.
type Deps struct {
	Links          ports.Links
	Crypto         ports.Crypto
	Identity       ports.Identity
	Chain          ports.Chain
	Revisions      ports.RevisionHistory
	RevisionFormat note.RevisionFormat
	Metas          ports.Metas
	Random         io.Reader
}

// Rewrap commits the share revisions of the files under the folder of a share.
type Rewrap struct{ deps Deps }

// NewRewrap returns the use case over the dependencies.
func NewRewrap(deps Deps) *Rewrap { return &Rewrap{deps: deps} }

// Execute commits a share revision for each live file under the folder of the root that is not one yet, with the
// blob of its head, so a pass that stopped halfway continues where it stopped.
func (r *Rewrap) Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) error {
	files, err := r.open(ctx, id, root)
	if err != nil {
		return err
	}
	heads, err := r.readHeads(ctx, files.remote)
	if err != nil {
		return err
	}
	var revisions []*note.Revision
	for _, head := range heads {
		revision, err := files.build(head)
		if err != nil {
			return err
		}
		if revision != nil {
			revisions = append(revisions, revision)
		}
	}
	for start := 0; start < len(revisions); start += batchSize {
		if err := r.commit(ctx, files, revisions[start:min(start+batchSize, len(revisions))]); err != nil {
			return err
		}
	}
	return nil
}

func (r *Rewrap) open(ctx context.Context, id domain.VaultID, root domainshare.Root) (*builder, error) {
	link, err := r.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return nil, err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return nil, fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, r.deps.Crypto, link)
	if err != nil {
		return nil, err
	}
	authors, err := r.getAuthors(ctx)
	if err != nil {
		return nil, err
	}
	own, err := r.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	shareKey, isKnown := root.GetKey()
	if !isKnown {
		return nil, domainshare.ErrNoKey
	}
	return &builder{
		random: r.deps.Random, metas: r.deps.Metas, format: r.deps.RevisionFormat, remote: remote, vaultKeys: keys, shareKey: shareKey, root: root, authors: authors,
		author: own.DeviceSignKey,
	}, nil
}

func (r *Rewrap) getAuthors(ctx context.Context) (trust.Authors, error) {
	own, err := r.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	stored, err := r.deps.Chain.GetAccountChain(ctx)
	if err != nil {
		return trust.Authors{}, err
	}
	return trust.NewAuthors(own.Chain, stored)
}

func (r *Rewrap) readHeads(ctx context.Context, remote []byte) ([]*note.StoredRevision, error) {
	var heads []*note.StoredRevision
	var since uint64
	for pages := 1; ; pages++ {
		page, err := r.deps.Revisions.GetPage(ctx, remote, since, 0)
		if err != nil {
			return nil, err
		}
		heads = append(heads, page.Changes...)
		if !page.HasMore {
			return heads, nil
		}
		if err := r.deps.RevisionFormat.CheckPage(pages, since, page.NextSeq, page.HasMore); err != nil {
			return nil, err
		}
		since = page.NextSeq
	}
}

func (r *Rewrap) commit(ctx context.Context, files *builder, batch []*note.Revision) error {
	for range maxTries {
		for _, revision := range batch {
			signature, err := r.deps.Identity.SignAsDevice(ctx, r.deps.RevisionFormat.GetRevisionMessage(revision))
			if err != nil {
				return err
			}
			revision.Signature = signature
		}
		response, err := r.deps.Revisions.Commit(ctx, files.remote, batch)
		if err != nil {
			return err
		}
		if response.IsCommitted {
			return nil
		}
		if batch, err = files.resolve(batch, response.Conflicts); err != nil || len(batch) == 0 {
			return err
		}
	}
	return domainshare.ErrLogBusy
}

// builder makes the share revisions of the heads of one vault under one share.
type builder struct {
	random    io.Reader
	metas     ports.Metas
	format    note.RevisionFormat
	remote    []byte
	vaultKeys []vaultlink.VaultKey
	shareKey  [32]byte
	root      domainshare.Root
	authors   trust.Authors
	author    []byte
}

func (b *builder) build(head *note.StoredRevision) (*note.Revision, error) {
	if head == nil {
		return nil, nil
	}
	rev := head.Revision
	if rev == nil || rev.IsDeleted || len(rev.ShareRootID) > 0 || !b.isVerified(head) {
		return nil, nil
	}
	meta, isOpen := b.openMeta(rev)
	if !isOpen {
		return nil, nil
	}
	relative, isUnder := domainshare.GetRelativePath(b.root.Folder, meta.Path)
	if !isUnder {
		return nil, nil
	}
	meta.Path = relative
	sealed, err := b.metas.SealShareMeta(b.random, b.shareKey, b.root.ID, rev.FileID, b.root.Epoch, meta)
	if err != nil {
		return nil, err
	}
	next := &note.Revision{
		VaultID: rev.VaultID, FileID: rev.FileID, ParentID: head.ID, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, EncryptedMeta: sealed, PathHash: rev.PathHash, ShareRootID: b.root.ID, Epoch: b.root.Epoch,
		AuthorKey: b.author, FileVersion: head.Revision.FileVersion + 1, IsDeleted: false, Signature: nil,
	}
	return next, nil
}

func (b *builder) openMeta(rev *note.Revision) (note.Meta, bool) {
	at := slices.IndexFunc(b.vaultKeys, func(one vaultlink.VaultKey) bool { return one.Epoch == rev.Epoch && len(one.Key) == 32 })
	if at < 0 {
		return note.Meta{}, false
	}
	meta, err := b.metas.OpenVaultMeta([32]byte(b.vaultKeys[at].Key), rev.VaultID, rev.FileID, rev.EncryptedMeta)
	return meta, err == nil
}

func (b *builder) isVerified(head *note.StoredRevision) bool {
	return note.CheckStoredRevision(head, b.remote, b.authors.IsTrusted, b.format) == nil
}

func (b *builder) resolve(batch []*note.Revision, conflicts []note.RevisionConflict) ([]*note.Revision, error) {
	var next []*note.Revision
	for _, revision := range batch {
		at := findConflict(conflicts, revision.FileID)
		if at == nil {
			next = append(next, revision)
			continue
		}
		if at.Kind != note.ConflictParentMismatch {
			return nil, fmt.Errorf("%w: %v", errUnknownKind, at.Kind)
		}
		rebuilt, err := b.build(at.Head)
		if err != nil {
			return nil, err
		}
		if rebuilt != nil {
			next = append(next, rebuilt)
		}
	}
	return next, nil
}

func findConflict(conflicts []note.RevisionConflict, fileID []byte) *note.RevisionConflict {
	for i := range conflicts {
		if bytes.Equal(conflicts[i].FileID, fileID) {
			return &conflicts[i]
		}
	}
	return nil
}
