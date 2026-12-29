package note

import (
	"bytes"
	"errors"
	"fmt"
)

// ErrUnverified means the revision does not verify or its metadata cannot be opened.
var ErrUnverified = errors.New("the revision does not verify")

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

// Head is a revision whose body a pull brings down, with its opened metadata.
type Head struct {
	Stored *StoredRevision
	Meta   Meta
}

// GetID returns the ID if the server returned a stored revision.
func (s *StoredRevision) GetID() []byte {
	if s == nil {
		return nil
	}
	return s.ID
}

// GetFileID returns nil when the payload is absent.
func (s *StoredRevision) GetFileID() []byte {
	if s == nil || s.Revision == nil {
		return nil
	}
	return s.Revision.FileID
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
	// ConflictParentMismatch means the revision uses a different parent from the vault head.
	ConflictParentMismatch ConflictKind = 1
	// ConflictPathTaken means another file has the requested path.
	ConflictPathTaken ConflictKind = 2
	// ConflictShareEpoch means the revision uses a different epoch from the share.
	ConflictShareEpoch ConflictKind = 3
)

// ErrTooManyPages means a read exceeded the number of pages it can follow.
var ErrTooManyPages = errors.New("the sync server sent more pages than a read follows")

// ErrPageStuck means a page with more results did not advance the cursor.
var ErrPageStuck = errors.New("the sync server sent a page that does not move past the position asked")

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

// MetaOpener opens the metadata of a revision with the key of its vault.
type MetaOpener interface {
	OpenVaultMeta(key [32]byte, vaultID, fileID, sealed []byte) (Meta, error)
}

// OpenStoredRevision checks the id and the signature of a stored revision, that it belongs to the remote vault, and that isTrusted names its author, and opens the
// metadata of a live revision with the vault key. A removal has no metadata and gives an empty Meta. Metadata that does
// not open with the key is ErrUnverified and ErrCannotOpenMeta.
func OpenStoredRevision(vaultKey [32]byte, stored *StoredRevision, remoteID []byte, isTrusted func(deviceSignKey []byte) bool, format RevisionFormat, opener MetaOpener) (Meta, error) {
	if err := CheckStoredRevision(stored, remoteID, isTrusted, format); err != nil {
		return Meta{}, err
	}
	rev := stored.Revision
	if rev.IsDeleted {
		return Meta{}, nil
	}
	meta, err := opener.OpenVaultMeta(vaultKey, rev.VaultID, rev.FileID, rev.EncryptedMeta)
	if errors.Is(err, ErrCannotOpenMeta) {
		return Meta{}, fmt.Errorf("%w: %w", ErrUnverified, ErrCannotOpenMeta)
	}
	if err != nil || len(meta.Key) != 32 {
		return Meta{}, ErrUnverified
	}
	if meta.Path, err = NormalizePath(meta.Path); err != nil {
		return Meta{}, ErrUnverified
	}
	if checkRevisionPath(meta.Path) != nil {
		return Meta{}, ErrUnverified
	}
	return meta, nil
}
