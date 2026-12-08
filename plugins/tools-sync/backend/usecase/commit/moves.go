package commit

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// CommitMoves commits files that have another path as revisions that change only their metadata: they name the
// blob of the head, so nothing is read or uploaded.
type CommitMoves struct{ deps Deps }

// NewCommitMoves returns the use case over the dependencies.
func NewCommitMoves(deps Deps) *CommitMoves { return &CommitMoves{deps: deps} }

// Execute commits the moves in batches of note.MaxBatchRevisions, each batch in one call, and returns one outcome for
// each move, in order.
func (u *CommitMoves) Execute(ctx context.Context, in ports.MoveInput) ([]ports.CommitOutcome, error) {
	author, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	outcomes := make([]ports.CommitOutcome, 0, len(in.Moves))
	for start := 0; start < len(in.Moves); start += note.MaxBatchRevisions {
		batch := in.Moves[start:min(start+note.MaxBatchRevisions, len(in.Moves))]
		revisions := make([]*note.Revision, len(batch))
		for i, move := range batch {
			if revisions[i], err = u.build(ctx, in, author.DeviceSignKey, move); err != nil {
				return nil, err
			}
		}
		done, err := commitBatch(ctx, u.deps, in.Vault, revisions)
		if err != nil {
			return nil, err
		}
		for i, outcome := range done {
			outcome.Path = batch[i].To
			if outcome.Status == transfer.Committed {
				outcome.Record = batch[i].Record
				outcome.Record.Path, outcome.Record.HeadRev, outcome.Record.Version = batch[i].To, outcome.RevID, batch[i].Record.Version+1
			}
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes, nil
}

func (u *CommitMoves) build(ctx context.Context, in ports.MoveInput, author []byte, move transfer.Move) (*note.Revision, error) {
	vault := in.Vault
	record := move.Record
	key, err := u.deps.Crypto.OpenData(ctx, note.GetRecordKeyContext(vault.ID, record.FileID), record.SealedKey)
	if err != nil {
		return nil, fmt.Errorf("open the key of %s: %w", record.Path, err)
	}
	meta := note.Meta{Path: move.To, Size: record.Size, MTime: record.ModifiedAt, Hash: record.BaseHash, Key: key, Kind: record.Kind}
	run := &batchRun{deps: u.deps, in: ports.CommitInput{VaultID: "", Vault: vault, Files: nil, Shares: in.Shares}, author: author}
	sealed, err := run.sealMeta(move.To, record.FileID, meta)
	if err != nil {
		return nil, err
	}
	revision := &note.Revision{
		VaultID: vault.ID, FileID: record.FileID, ParentID: record.HeadRev, BlobID: record.BlobID, BlobHash: record.BlobHash, BlobSize: record.BlobSize,
		EncryptedMeta: sealed.encoded, PathHash: note.HashPath(vault.Key, move.To), ShareRootID: sealed.shareID,
		IsDeleted: false, Epoch: sealed.epoch, AuthorKey: author, Signature: nil, FileVersion: record.Version + 1,
	}
	return revision, u.deps.signRevision(ctx, revision)
}

// CommitRemovals commits the removal of files as tombstones: no blob, no metadata, at the newest key epoch of the vault, which
// the server requires of every revision outside a share.
type CommitRemovals struct{ deps Deps }

// NewCommitRemovals returns the use case over the dependencies.
func NewCommitRemovals(deps Deps) *CommitRemovals { return &CommitRemovals{deps: deps} }

// Execute commits the removals in batches of note.MaxBatchRevisions and returns one outcome for each.
func (u *CommitRemovals) Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error) {
	author, err := u.deps.Identity.GetPublicIdentity(ctx)
	if err != nil {
		return nil, err
	}
	outcomes := make([]ports.CommitOutcome, 0, len(in.Records))
	for start := 0; start < len(in.Records); start += note.MaxBatchRevisions {
		batch := in.Records[start:min(start+note.MaxBatchRevisions, len(in.Records))]
		revisions := make([]*note.Revision, len(batch))
		for i, record := range batch {
			revisions[i] = &note.Revision{
				VaultID: in.Vault.ID, FileID: record.FileID, ParentID: record.HeadRev, BlobID: nil, BlobHash: nil, BlobSize: 0,
				EncryptedMeta: nil, PathHash: note.HashPath(in.Vault.Key, record.Path), ShareRootID: nil,
				IsDeleted: true, Epoch: in.Vault.GetNewest().Epoch, AuthorKey: author.DeviceSignKey, Signature: nil, FileVersion: record.Version + 1,
			}
			if err := u.deps.signRevision(ctx, revisions[i]); err != nil {
				return nil, err
			}
		}
		done, err := commitBatch(ctx, u.deps, in.Vault, revisions)
		if err != nil {
			return nil, err
		}
		for i, outcome := range done {
			outcome.Path, outcome.Record = batch[i].Path, batch[i]
			outcomes = append(outcomes, outcome)
		}
	}
	return outcomes, nil
}

func commitBatch(ctx context.Context, deps Deps, vault transfer.Vault, revisions []*note.Revision) ([]ports.CommitOutcome, error) {
	response, err := deps.Revisions.Commit(ctx, vault.ID, revisions)
	if err != nil {
		return nil, err
	}
	if response.IsCommitted && len(response.Revisions) != len(revisions) {
		return nil, fmt.Errorf("%w: %d stored revisions for %d items", errUnexpectedAnswer, len(response.Revisions), len(revisions))
	}
	outcomes := make([]ports.CommitOutcome, len(revisions))
	for i, revision := range revisions {
		outcomes[i] = ports.CommitOutcome{
			Path: "", Status: transfer.Committed, FileID: revision.FileID, RevID: nil, Head: nil, ExistingFileID: nil, Record: transfer.NewEmptyRecord(), Failure: nil,
		}
		if response.IsCommitted {
			outcomes[i].RevID = response.Revisions[i].GetID()
			continue
		}
		outcomes[i].Status = transfer.ParentMismatch
		if conflict := findConflict(response.Conflicts, revision.FileID); conflict != nil {
			outcomes[i].Head, outcomes[i].ExistingFileID, outcomes[i].Status = conflict.Head, conflict.ExistingFileID, getStatus(conflict.Kind)
		}
	}
	return outcomes, nil
}
