// Package verify opens the metadata of a revision from the server and checks its signature and its path.
package verify

import (
	"path"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Verifier opens the revisions of one remote vault.
type Verifier struct {
	format note.RevisionFormat
	metas  ports.Metas
	remote []byte
	keys   []vaultlink.VaultKey
	in     ports.PullInput
}

// New returns the verifier of one pull: a revision of the vault opens with a key of keys, one of a share with the
// key of a share of the input.
func New(format note.RevisionFormat, metas ports.Metas, remote []byte, keys []vaultlink.VaultKey, in ports.PullInput) *Verifier {
	return &Verifier{format: format, metas: metas, remote: remote, keys: keys, in: in}
}

// Check returns the metadata of a revision whose signature, author and path hold.
func (v *Verifier) Check(stored *note.StoredRevision) (note.Meta, error) {
	if stored == nil || stored.Revision == nil {
		return note.Meta{}, note.ErrUnverified
	}
	rev := stored.Revision
	if len(rev.ShareRootID) > 0 {
		return v.openShareMeta(stored)
	}
	key, isKnown := v.getKey(rev.Epoch)
	if !isKnown && !rev.IsDeleted {
		return note.Meta{}, note.ErrUnknownEpoch
	}
	return note.OpenStoredRevision(key, stored, v.remote, v.in.IsAuthor, v.format, v.metas)
}

func (v *Verifier) openShareMeta(stored *note.StoredRevision) (note.Meta, error) {
	rev := stored.Revision
	root, isFound := share.FindRootByID(v.in.Shares, rev.ShareRootID)
	if !isFound {
		return note.Meta{}, note.ErrUnknownShare
	}
	if err := note.CheckStoredRevision(stored, v.remote, v.in.IsAuthor, v.format); err != nil || rev.IsDeleted {
		return note.Meta{}, err
	}
	key, isKnown := root.Keys.Get(rev.Epoch)
	if !isKnown {
		return note.Meta{}, note.ErrUnknownEpoch
	}
	meta, err := v.metas.OpenShareMeta(key, root.ID, rev.FileID, rev.Epoch, rev.EncryptedMeta)
	if err != nil || len(meta.Key) != 32 {
		return note.Meta{}, note.ErrUnverified
	}
	meta.Path = path.Join(root.Folder, meta.Path)
	if _, isUnder := share.GetRelativePath(root.Folder, meta.Path); !isUnder {
		return note.Meta{}, note.ErrUnverified
	}
	if meta.Path, err = note.NormalizePath(meta.Path); err != nil || note.CheckRemotePath(meta.Path) != nil {
		return note.Meta{}, note.ErrUnverified
	}
	return meta, nil
}

func (v *Verifier) getKey(epoch uint32) ([32]byte, bool) {
	at := slices.IndexFunc(v.keys, func(one vaultlink.VaultKey) bool { return one.Epoch == epoch })
	if at < 0 || len(v.keys[at].Key) != 32 {
		return [32]byte{}, false
	}
	return [32]byte(v.keys[at].Key), true
}
