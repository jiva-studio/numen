package share

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// CreateShare makes the share root of a folder and rewraps the files under it.
type CreateShare struct{ base }

// NewCreateShare returns the use case over the dependencies.
func NewCreateShare(deps Deps) *CreateShare { return &CreateShare{base: base{deps: deps}} }

// Execute shares the folder of the vault with no reader yet; an empty folder is the whole vault. It refuses a folder
// inside a share or holding one, a vault that is received and a vault that is not synced. It returns after the files are
// rewrapped; a rewrap that ends early is resumed by the next pass over the vault.
func (u *CreateShare) Execute(ctx context.Context, id domain.VaultID, folder string) error {
	normalized := domainshare.NormalizeFolder(folder)
	remote, err := u.getRemote(ctx, id)
	if err != nil {
		return err
	}
	roots, err := NewReadShares(u.deps).Execute(ctx, id)
	if err != nil {
		return err
	}
	if err := domainshare.CheckNesting(normalized, domainshare.ListFolders(roots)); err != nil {
		return err
	}
	root, err := u.create(ctx, id, remote, normalized)
	if err != nil {
		return err
	}
	return newRewrap(u.base).run(ctx, id, root)
}

func (u *CreateShare) create(ctx context.Context, id domain.VaultID, remote []byte, folder string) (domainshare.Root, error) {
	shareID, err := note.NewID(u.deps.Random, idSize)
	if err != nil {
		return domainshare.Root{}, err
	}
	key, err := note.NewID(u.deps.Random, keySize)
	if err != nil {
		return domainshare.Root{}, err
	}
	keys := domainshare.Keys{}.Add(0, [32]byte(key))
	body := domainshare.OwnerBody{Folder: folder, Key: key, Reader: nil, AccountEpoch: 0, At: time.Time{}}
	entry, err := u.sign(ctx, id, shareID, 1, [32]byte{}, draft{
		kind: domainshare.LogCreate, subject: nil, vaultID: remote, epoch: 0, key: [32]byte(key), folder: folder, body: body, seals: nil, previous: nil,
		readerRevokes: 0, hasCurrentBoxes: true,
	})
	if err != nil {
		return domainshare.Root{}, err
	}
	if err := u.setPhase(ctx, id, shareID, domainshare.PhaseCreated); err != nil {
		return domainshare.Root{}, err
	}
	if err := u.appendEntry(ctx, entry, nil, 0); err != nil {
		return domainshare.Root{}, errors.Join(err, u.dropPhase(ctx, id, shareID))
	}
	return domainshare.Root{
		ID: shareID, VaultID: remote, Folder: folder, Epoch: 0, Keys: keys, Readers: nil, Version: 1,
		HeadID: u.deps.ShareFormat.GetEntryID(entry), IsClosed: false, Phase: domainshare.PhaseCreated, Rotation: domainshare.RotationMark{Epoch: 0, IsSet: false},
		Account: domainshare.AccountEpochs{Key: 0, Device: 0},
	}, nil
}

// RewrapFolder rewraps the files of a share that is not rewrapped yet.
type RewrapFolder struct{ base }

// NewRewrapFolder returns the use case over the dependencies.
func NewRewrapFolder(deps Deps) *RewrapFolder { return &RewrapFolder{base: base{deps: deps}} }

// Execute commits a share revision for each live file under the folder of the root that is not one yet, with the
// blob of its head, so a pass that stopped halfway continues where it stopped.
func (u *RewrapFolder) Execute(ctx context.Context, id domain.VaultID, root domainshare.Root) error {
	return newRewrap(u.base).run(ctx, id, root)
}

type rewrap struct {
	base
	remote    []byte
	vaultKeys []vaultlink.VaultKey
	shareKey  [32]byte
	root      domainshare.Root
	authors   trust.Authors
	author    []byte
}

func newRewrap(b base) *rewrap {
	empty := domainshare.Root{
		ID: nil, VaultID: nil, Folder: "", Epoch: 0, Keys: nil, Readers: nil, Version: 0, HeadID: [32]byte{}, IsClosed: false, Phase: "",
		Rotation: domainshare.RotationMark{Epoch: 0, IsSet: false},
		Account:  domainshare.AccountEpochs{Key: 0, Device: 0},
	}
	return &rewrap{base: b, remote: nil, vaultKeys: nil, shareKey: [32]byte{}, root: empty, authors: trust.Authors{}, author: nil}
}

func (r *rewrap) run(ctx context.Context, id domain.VaultID, root domainshare.Root) error {
	if err := r.open(ctx, id, root); err != nil {
		return err
	}
	heads, err := r.readHeads(ctx)
	if err != nil {
		return err
	}
	var revisions []*note.Revision
	for _, head := range heads {
		revision, err := r.build(head)
		if err != nil {
			return err
		}
		if revision != nil {
			revisions = append(revisions, revision)
		}
	}
	for start := 0; start < len(revisions); start += batchSize {
		if err := r.commit(ctx, revisions[start:min(start+batchSize, len(revisions))]); err != nil {
			return err
		}
	}
	return r.setPhase(ctx, id, root.ID, domainshare.PhaseRewrapped)
}

func (r *rewrap) open(ctx context.Context, id domain.VaultID, root domainshare.Root) error {
	link, err := r.deps.Links.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, r.deps.Crypto, link)
	if err != nil {
		return err
	}
	if r.authors, err = r.getAuthors(ctx); err != nil {
		return err
	}
	own, err := r.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return err
	}
	shareKey, isKnown := root.GetKey()
	if !isKnown {
		return errNoKey
	}
	r.remote, r.vaultKeys, r.shareKey, r.root, r.author = remote, keys, shareKey, root, own.DeviceSignKey
	return nil
}

func (r *rewrap) readHeads(ctx context.Context) ([]*note.StoredRevision, error) {
	var heads []*note.StoredRevision
	var since uint64
	for pages := 1; ; pages++ {
		page, err := r.deps.Revisions.GetPage(ctx, r.remote, since, 0)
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

func (r *rewrap) build(head *note.StoredRevision) (*note.Revision, error) {
	if head == nil {
		return nil, nil
	}
	rev := head.Revision
	if rev == nil || rev.IsDeleted || len(rev.ShareRootID) > 0 || !r.isVerified(head) {
		return nil, nil
	}
	meta, isOpen := r.openMeta(rev)
	if !isOpen {
		return nil, nil
	}
	relative, isUnder := domainshare.GetRelativePath(r.root.Folder, meta.Path)
	if !isUnder {
		return nil, nil
	}
	meta.Path = relative
	sealed, err := domainshare.SealMeta(r.deps.Random, r.shareKey, r.root.ID, rev.FileID, r.root.Epoch, meta)
	if err != nil {
		return nil, err
	}
	next := &note.Revision{
		VaultID: rev.VaultID, FileID: rev.FileID, ParentID: head.ID, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, EncryptedMeta: sealed, PathHash: rev.PathHash, ShareRootID: r.root.ID, Epoch: r.root.Epoch,
		AuthorKey: r.author, FileVersion: head.Revision.FileVersion + 1, IsDeleted: false, Signature: nil,
	}
	return next, nil
}

func (r *rewrap) openMeta(rev *note.Revision) (note.Meta, bool) {
	at := slices.IndexFunc(r.vaultKeys, func(one vaultlink.VaultKey) bool { return one.Epoch == rev.Epoch && len(one.Key) == 32 })
	if at < 0 {
		return note.Meta{}, false
	}
	meta, err := note.OpenMeta([32]byte(r.vaultKeys[at].Key), rev.VaultID, rev.FileID, rev.EncryptedMeta)
	return meta, err == nil
}

func (r *rewrap) isVerified(head *note.StoredRevision) bool {
	return note.CheckStoredRevision(head, r.remote, r.authors.IsTrusted, r.deps.RevisionFormat) == nil
}

func (r *rewrap) commit(ctx context.Context, batch []*note.Revision) error {
	for range maxTries {
		for _, revision := range batch {
			signature, err := r.deps.Identity.SignAsDevice(ctx, r.deps.RevisionFormat.GetRevisionMessage(revision))
			if err != nil {
				return err
			}
			revision.Signature = signature
		}
		response, err := r.deps.Revisions.Commit(ctx, r.remote, batch)
		if err != nil {
			return err
		}
		if response.IsCommitted {
			return nil
		}
		if batch, err = r.resolve(batch, response.Conflicts); err != nil || len(batch) == 0 {
			return err
		}
	}
	return domainshare.ErrLogBusy
}

func (r *rewrap) resolve(batch []*note.Revision, conflicts []note.RevisionConflict) ([]*note.Revision, error) {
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
		rebuilt, err := r.build(at.Head)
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
