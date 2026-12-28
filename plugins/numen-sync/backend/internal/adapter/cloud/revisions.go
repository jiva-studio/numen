package cloud

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/libs/shared/identity"
	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncv1 "github.com/jiva-studio/numen/libs/shared/syncprotocol/gen/numen/sync/v1"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
)

type revisionClient interface {
	CommitRevisions(ctx context.Context, vaultID []byte, revisions []*syncv1.Revision) (*syncv1.CommitRevisionsResponse, error)
	GetChanges(ctx context.Context, vaultID []byte, sinceSeq uint64, limit uint32) (*syncv1.GetChangesResponse, error)
}

// Revisions reads and commits the revisions of a vault.
type Revisions struct {
	client revisionClient
}

// NewRevisions returns the revision history over the cloud operations.
func NewRevisions(client revisionClient) *Revisions {
	return &Revisions{client: client}
}

func (r *Revisions) GetPage(ctx context.Context, vaultID []byte, since uint64, limit uint32) (note.RevisionPage, error) {
	page, err := r.client.GetChanges(ctx, vaultID, since, limit)
	if err != nil {
		return note.RevisionPage{}, err
	}
	return note.RevisionPage{
		Changes: convertStored(page.GetChanges()), NextSeq: page.GetNextSeq(), HasMore: page.GetHasMore(),
		HeadSeq: page.GetHeadSeq() + since, IsReset: page.GetReset_(), RestoreEpochID: page.GetRestoreEpochId(),
	}, nil
}

func (r *Revisions) Commit(ctx context.Context, vaultID []byte, revisions []*note.Revision) (note.CommitResult, error) {
	batch := make([]*syncv1.Revision, len(revisions))
	for i, revision := range revisions {
		batch[i] = convertWireRevision(revision)
	}
	answer, err := r.client.CommitRevisions(ctx, vaultID, batch)
	if err != nil {
		return note.CommitResult{}, err
	}
	conflicts := make([]note.RevisionConflict, len(answer.GetConflicts()))
	for i, item := range answer.GetConflicts() {
		conflicts[i] = note.RevisionConflict{
			FileID: item.GetFileId(), Kind: note.ConflictKind(item.GetKind()), Head: convertStoredRevision(item.GetHead()),
			ExistingFileID: item.GetExistingFileId(), ShareEpoch: item.GetShareEpoch(),
		}
	}
	return note.CommitResult{
		IsCommitted: answer.GetCommitted(), Seq: answer.GetSeq(), Revisions: convertStored(answer.GetRevisions()), Conflicts: conflicts,
	}, nil
}

func convertStored(entries []*syncv1.StoredRevision) []*note.StoredRevision {
	revisions := make([]*note.StoredRevision, len(entries))
	for i, entry := range entries {
		revisions[i] = convertStoredRevision(entry)
	}
	return revisions
}

func convertStoredRevision(entry *syncv1.StoredRevision) *note.StoredRevision {
	if entry == nil {
		return nil
	}
	return &note.StoredRevision{Revision: convertRevision(entry.GetRevision()), ID: entry.GetRevId(), Seq: entry.GetSeq()}
}

func convertRevision(rev *syncv1.Revision) *note.Revision {
	if rev == nil {
		return nil
	}
	return &note.Revision{
		VaultID: rev.GetVaultId(), FileID: rev.GetFileId(), ParentID: rev.GetParentRev(), BlobID: rev.GetBlobId(), BlobHash: rev.GetBlobHash(),
		BlobSize: rev.GetBlobSize(), EncryptedMeta: rev.GetEncMeta(), PathHash: rev.GetPathHash(), ShareRootID: rev.GetShareRootId(),
		IsDeleted: rev.GetDeleted(), Epoch: rev.GetEpoch(), AuthorKey: rev.GetAuthorDeviceSignKey(), Signature: rev.GetSignature(),
		FileVersion: rev.GetFileVersion(),
	}
}

func convertWireRevision(rev *note.Revision) *syncv1.Revision {
	if rev == nil {
		return nil
	}
	return &syncv1.Revision{
		VaultId: rev.VaultID, FileId: rev.FileID, ParentRev: rev.ParentID, BlobId: rev.BlobID, BlobHash: rev.BlobHash, BlobSize: rev.BlobSize,
		EncMeta: rev.EncryptedMeta, PathHash: rev.PathHash, ShareRootId: rev.ShareRootID, Deleted: rev.IsDeleted, Epoch: rev.Epoch,
		AuthorDeviceSignKey: rev.AuthorKey, Signature: rev.Signature, FileVersion: rev.FileVersion,
	}
}

// RevisionFormat encodes signed revisions and checks pages in the v1 format.
type RevisionFormat struct{}

func (RevisionFormat) CheckRevision(rev *note.Revision) error {
	return syncprotocol.CheckRevision(convertWireRevision(rev))
}

func (RevisionFormat) GetRevisionID(rev *note.Revision) [32]byte {
	return syncprotocol.GetRevisionID(convertWireRevision(rev))
}

func (RevisionFormat) GetRevisionMessage(rev *note.Revision) []byte {
	return syncprotocol.GetRevisionMessage(convertWireRevision(rev))
}

func (RevisionFormat) CheckPage(pages int, since, next uint64, hasMore bool) error {
	err := syncprotocol.CheckPage(pages, since, next, hasMore)
	switch {
	case errors.Is(err, syncprotocol.ErrPageStuck):
		return classifiedError{error: err, kind: note.ErrPageStuck}
	case errors.Is(err, syncprotocol.ErrTooManyPages):
		return classifiedError{error: err, kind: note.ErrTooManyPages}
	default:
		return err
	}
}

func (RevisionFormat) VerifySignature(key, signature, message []byte) bool {
	return verifySignature(key, signature, message)
}

func verifySignature(key, signature, message []byte) bool {
	return len(signature) == 64 && identity.VerifyForPlugin(key, accountprotocol.SignInPluginID, message, [64]byte(signature))
}
