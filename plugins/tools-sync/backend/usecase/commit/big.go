package commit

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func (r *batchRun) executeBig(ctx context.Context, vaultID domain.VaultID, file transfer.File) (ports.CommitOutcome, error) {
	path, err := note.NormalizePath(file.Path)
	if err != nil {
		return ports.CommitOutcome{}, fmt.Errorf("commit %s: %w", file.Path, err)
	}
	fileID, err := r.getFileID(ctx, vaultID, path, file.FileID)
	if err != nil {
		return ports.CommitOutcome{}, err
	}
	sent, err := r.deps.Uploads.Execute(ctx, transfer.UploadInput{
		Vault: vaultID, RemoteID: r.in.Vault.ID, Path: path, Stat: *file.Stat, FileID: fileID, ParentRev: file.ParentRev,
	})
	if errors.Is(err, transfer.ErrBlobTooLarge) {
		return ports.CommitOutcome{
			Path: file.Path, Status: transfer.TooLarge, FileID: nil, RevID: nil, Head: nil, ExistingFileID: nil, Record: transfer.NewEmptyRecord(), Failure: nil,
		}, nil
	}
	if transfer.IsRejectedByStorage(err) {
		return ports.CommitOutcome{
			Path: file.Path, Status: transfer.StorageRejected, FileID: nil, RevID: nil, Head: nil, ExistingFileID: nil, Record: transfer.NewEmptyRecord(), Failure: err,
		}, nil
	}
	if err != nil {
		return ports.CommitOutcome{}, err
	}
	kind := note.GetKind(path)
	meta := note.Meta{Path: path, Size: file.Stat.Size, MTime: file.ModifiedAt, Hash: file.Stat.Hash, Key: sent.Key[:], Kind: kind}
	sealed, err := r.sealMeta(path, fileID, meta)
	if err != nil {
		return ports.CommitOutcome{}, err
	}
	revision := &note.Revision{
		VaultID: r.in.Vault.ID, FileID: fileID, ParentID: file.ParentRev, BlobID: sent.BlobID, BlobHash: sent.BlobHash[:], BlobSize: sent.BlobSize,
		EncryptedMeta: sealed.encoded, PathHash: note.HashPath(r.in.Vault.Key, path), ShareRootID: sealed.shareID, Epoch: sealed.epoch,
		IsDeleted: false, AuthorKey: r.author, Signature: nil, FileVersion: file.ParentVersion + 1,
	}
	if err := r.deps.signRevision(ctx, revision); err != nil {
		return ports.CommitOutcome{}, err
	}
	sealedKey, err := r.deps.Crypto.SealData(ctx, note.GetRecordKeyContext(r.in.Vault.ID, fileID), sent.Key[:])
	if err != nil {
		return ports.CommitOutcome{}, err
	}
	done, err := commitBatch(ctx, r.deps, r.in.Vault, []*note.Revision{revision})
	if err != nil {
		return ports.CommitOutcome{}, err
	}
	outcome := done[0]
	outcome.Path = file.Path
	outcome = r.settleClash(outcome)
	if outcome.Status == transfer.Committed {
		outcome.Record = transfer.FileRecord{
			FileID: fileID, Path: path, BaseHash: file.Stat.Hash, HeadRev: outcome.RevID, Size: file.Stat.Size, ModifiedAt: file.ModifiedAt, Kind: kind,
			BlobID: sent.BlobID, BlobHash: sent.BlobHash[:], BlobSize: sent.BlobSize, SealedKey: sealedKey, Version: revision.FileVersion,
			SentHash: "",
		}
		return outcome, r.deps.Uploads.Forget(ctx, vaultID, fileID)
	}
	if len(file.FileID) == 0 {
		return outcome, dropClashed(ctx, r.deps.Uploads, vaultID, r.in.Vault.ID, fileID, outcome.Status)
	}
	return outcome, nil
}

func dropClashed(ctx context.Context, uploads Uploader, vaultID domain.VaultID, remote, fileID []byte, status transfer.CommitStatus) error {
	if status != transfer.PathTaken && status != transfer.CaseClash {
		return nil
	}
	return uploads.Drop(ctx, vaultID, remote, fileID)
}

func (r *batchRun) getFileID(ctx context.Context, vaultID domain.VaultID, path string, fileID []byte) ([]byte, error) {
	if len(fileID) > 0 {
		return fileID, nil
	}
	kept, err := r.deps.Uploads.FindNewFileID(ctx, vaultID, path)
	if err != nil || len(kept) > 0 {
		return kept, err
	}
	return note.NewID(r.deps.Random, 16)
}
