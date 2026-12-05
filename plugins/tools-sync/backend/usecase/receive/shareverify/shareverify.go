// Package shareverify verifies the changes a server serves of a received share: the signature of an author the
// owner trusts, the share the revision belongs to and its epoch, and opens the metadata of a revision.
package shareverify

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/trust"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

var errUnverified = errors.New("the change does not verify")

// Share is what the reader verified of the share log: the share, the vault it shares, the epoch the log ends at,
// the authors the owner trusts and the keys of the epochs.
type Share struct {
	RootID  []byte
	VaultID []byte
	Epoch   uint32
	Authors trust.Authors
	Keys    domainshare.Keys
}

// Verifier verifies the changes of one share.
type Verifier struct {
	format note.ShareRevisionFormat
	metas  ports.Metas
	share  Share
}

// NewVerifier returns the verifier of the changes of the share.
func NewVerifier(format note.ShareRevisionFormat, metas ports.Metas, share Share) *Verifier {
	return &Verifier{format: format, metas: metas, share: share}
}

// Verify returns nil for a change an author the owner trusts signed for the vault, and an error wrapping
// domainshare.ErrRolledBack for a revision of an epoch past the end of the share log.
func (v *Verifier) Verify(change *note.SharedRevision) error {
	if err := v.format.CheckShareRevision(change); err != nil {
		return err
	}
	metaHash, err := getMetaHash(change)
	if err != nil {
		return err
	}
	if !v.isSigned(change.Stored, metaHash) {
		return errUnverified
	}
	return v.checkMembership(change)
}

func getMetaHash(change *note.SharedRevision) ([32]byte, error) {
	if len(change.MetaHash) != len([32]byte{}) {
		return [32]byte{}, errUnverified
	}
	metaHash := [32]byte(change.MetaHash)
	if !change.HasLeft && domainshare.GetMetaHash(change.Stored.Revision.EncryptedMeta) != metaHash {
		return [32]byte{}, errUnverified
	}
	return metaHash, nil
}

func (v *Verifier) isSigned(stored *note.StoredRevision, metaHash [32]byte) bool {
	rev := stored.Revision
	id := v.format.GetShareRevisionID(rev, metaHash)
	author := rev.AuthorKey
	return len(rev.Signature) == 64 && bytes.Equal(stored.ID, id[:]) && v.share.Authors.IsTrusted(author) &&
		bytes.Equal(rev.VaultID, v.share.VaultID) &&
		v.format.VerifySignature(author, rev.Signature, v.format.GetShareRevisionMessage(rev, metaHash))
}

func (v *Verifier) checkMembership(change *note.SharedRevision) error {
	rev := change.Stored.Revision
	isOfShare := bytes.Equal(rev.ShareRootID, v.share.RootID)
	if change.HasLeft == isOfShare {
		return errUnverified
	}
	if isOfShare && rev.Epoch > v.share.Epoch {
		return fmt.Errorf("%w: a revision has epoch %d and the share log held ends at epoch %d", domainshare.ErrRolledBack, rev.Epoch, v.share.Epoch)
	}
	return nil
}

// OpenMeta opens the metadata of the revision with the key of its epoch, and returns false when the key is not
// known, the metadata does not open or its path is not a path a share may write.
func (v *Verifier) OpenMeta(rev *note.Revision) (note.Meta, bool) {
	key, isKnown := v.share.Keys.Get(rev.Epoch)
	if !isKnown {
		return note.Meta{}, false
	}
	meta, err := v.metas.OpenShareMeta(key, v.share.RootID, rev.FileID, rev.Epoch, rev.EncryptedMeta)
	if err != nil || len(meta.Key) != len([32]byte{}) {
		return note.Meta{}, false
	}
	if meta.Path, err = note.NormalizePath(meta.Path); err != nil {
		return note.Meta{}, false
	}
	if note.CheckRemotePath(meta.Path) != nil {
		return note.Meta{}, false
	}
	return meta, true
}
