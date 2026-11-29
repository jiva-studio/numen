package note

import (
	"bytes"
)

// Revision describes a signed change to a file or a removal.
type Revision struct {
	VaultID       []byte
	FileID        []byte
	ParentID      []byte
	BlobID        []byte
	BlobHash      []byte
	BlobSize      uint64
	EncryptedMeta []byte
	PathHash      []byte
	ShareRootID   []byte
	IsDeleted     bool
	Epoch         uint32
	AuthorKey     []byte
	Signature     []byte
	FileVersion   uint64
}

// StoredRevision is a revision at a position in a vault's history.
type StoredRevision struct {
	Revision *Revision
	ID       []byte
	Seq      uint64
}

// GetID returns the ID if the server returned a stored revision.
func (s *StoredRevision) GetID() []byte {
	if s == nil {
		return nil
	}
	return s.ID
}

// RevisionPage is a page of changes in a vault.
type RevisionPage struct {
	Changes        []*StoredRevision
	NextSeq        uint64
	HasMore        bool
	HeadSeq        uint64
	IsReset        bool
	RestoreEpochID []byte
}

// CommitResult is the outcome of committing revisions.
type CommitResult struct {
	IsCommitted bool
	Seq         uint64
	Revisions   []*StoredRevision
	Conflicts   []RevisionConflict
}

// RevisionConflict is a revision the server refused and the head that prevented the commit.
type RevisionConflict struct {
	FileID         []byte
	Kind           ConflictKind
	Head           *StoredRevision
	ExistingFileID []byte
	ShareEpoch     uint32
}

// ConflictKind describes the server's reason for refusing a revision.
type ConflictKind int32

const (
	// ConflictPathTaken means another file has the requested path.
	ConflictPathTaken ConflictKind = 2
	// ConflictShareEpoch means the revision uses a different epoch from the share.
	ConflictShareEpoch ConflictKind = 3
)

// RevisionFormat describes the canonical, signed representation of a revision.
type RevisionFormat interface {
	CheckRevision(revision *Revision) error
	GetRevisionID(revision *Revision) [32]byte
	GetRevisionMessage(revision *Revision) []byte
	CheckPage(pages int, since, next uint64, hasMore bool) error
	VerifySignature(key, signature, message []byte) bool
}

// CheckStoredRevision checks the signed identity, the vault, and the author's trust.
func CheckStoredRevision(stored *StoredRevision, vaultID []byte, isTrusted func([]byte) bool, format RevisionFormat) error {
	if stored == nil || stored.Revision == nil {
		return ErrUnverified
	}
	rev := stored.Revision
	if !bytes.Equal(rev.VaultID, vaultID) || format.CheckRevision(rev) != nil {
		return ErrUnverified
	}
	proof := revisionProof{version: rev.FileVersion, author: rev.AuthorKey, signature: rev.Signature, id: format.GetRevisionID(rev)}
	if !verifyRevision(proof, stored.ID, format.GetRevisionMessage(rev), isTrusted, format.VerifySignature) {
		return ErrUnverified
	}
	return nil
}

type revisionProof struct {
	version   uint64
	author    []byte
	signature []byte
	id        [32]byte
}

func verifyRevision(proof revisionProof, storedID, message []byte, isTrusted func([]byte) bool, verify func([]byte, []byte, []byte) bool) bool {
	return proof.version > 0 && bytes.Equal(storedID, proof.id[:]) && len(proof.signature) == 64 &&
		verify(proof.author, proof.signature, message) && isTrusted(proof.author)
}
