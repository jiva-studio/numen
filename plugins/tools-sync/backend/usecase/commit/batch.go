package commit

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

type batchRun struct {
	deps   Deps
	in     ports.CommitInput
	author []byte
}

// sealedMeta is the sealed metadata of a revision and, for a note in a shared folder, the share and its epoch.
type sealedMeta struct {
	encoded []byte
	shareID []byte
	epoch   uint32
}

// sealedNote is a note sealed and signed, ready to commit.
type sealedNote struct {
	index    int
	blob     []byte
	revision *note.Revision
	record   transfer.FileRecord
}

func (r *batchRun) execute(ctx context.Context, files []transfer.File) ([]ports.CommitOutcome, error) {
	outcomes := make([]ports.CommitOutcome, len(files))
	var items []*sealedNote
	for i, file := range files {
		item, err := r.seal(ctx, file, i)
		if errors.Is(err, transfer.ErrBlobTooLarge) {
			outcomes[i] = ports.CommitOutcome{Path: file.Path, Status: transfer.TooLarge, FileID: nil, RevID: nil, Head: nil, ExistingFileID: nil, Record: transfer.NewEmptyRecord(), Failure: nil}
			continue
		}
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if len(items) == 0 {
		return outcomes, nil
	}
	stored, err := r.upload(ctx, items, files, outcomes)
	if err != nil {
		return nil, err
	}
	if err := r.commit(ctx, stored, files, outcomes); err != nil {
		return nil, err
	}
	return outcomes, nil
}

func (r *batchRun) seal(ctx context.Context, file transfer.File, index int) (*sealedNote, error) {
	path, err := note.NormalizePath(file.Path)
	if err != nil {
		return nil, fmt.Errorf("commit %s: %w", file.Path, err)
	}
	fileID := file.FileID
	if len(fileID) == 0 {
		if fileID, err = note.NewID(r.deps.Random, 16); err != nil {
			return nil, err
		}
	}
	key, err := note.NewID(r.deps.Random, 32)
	if err != nil {
		return nil, err
	}
	kind := note.GetKind(path)
	blob, err := r.deps.Sealer.Seal(r.deps.Random, [32]byte(key), [16]byte(fileID), file.Content, kind != note.KindBinary)
	if err != nil {
		return nil, err
	}
	meta := note.Meta{Path: path, Size: int64(len(file.Content)), MTime: file.ModifiedAt, Hash: note.Hash(file.Content), Key: key, Kind: kind}
	sealed, err := r.sealMeta(path, fileID, meta)
	if err != nil {
		return nil, err
	}
	hash := sha256.Sum256(blob)
	revision := &note.Revision{
		VaultID: r.in.Vault.ID, FileID: fileID, ParentID: file.ParentRev, BlobID: nil, BlobHash: hash[:], BlobSize: uint64(len(blob)),
		EncryptedMeta: sealed.encoded, PathHash: note.HashPath(r.in.Vault.Key, path), ShareRootID: sealed.shareID, Epoch: sealed.epoch,
		IsDeleted: false, AuthorKey: r.author, Signature: nil, FileVersion: file.ParentVersion + 1,
	}
	sealedKey, err := r.deps.Crypto.SealData(ctx, note.GetRecordKeyContext(r.in.Vault.ID, fileID), key)
	if err != nil {
		return nil, err
	}
	record := transfer.FileRecord{
		FileID: fileID, Path: path, BaseHash: meta.Hash, HeadRev: nil, Size: meta.Size, ModifiedAt: meta.MTime, Kind: kind,
		BlobID: nil, BlobHash: hash[:], BlobSize: uint64(len(blob)), SealedKey: sealedKey, Version: revision.FileVersion,
		SentHash: "",
	}
	return &sealedNote{index: index, blob: blob, revision: revision, record: record}, nil
}

func (r *batchRun) upload(ctx context.Context, items []*sealedNote, files []transfer.File, outcomes []ports.CommitOutcome) ([]*sealedNote, error) {
	sizes := make([]uint64, len(items))
	for i, item := range items {
		sizes[i] = uint64(len(item.blob))
	}
	uploads, err := r.deps.Blobs.ReserveBlobs(ctx, r.in.Vault.ID, sizes)
	if err != nil {
		return nil, fmt.Errorf("reserve blobs: %w", err)
	}
	if len(uploads) != len(items) {
		return nil, fmt.Errorf("reserve blobs: the server made %d reservations for %d blobs", len(uploads), len(items))
	}
	reservations, failures, err := r.putBlobs(ctx, uploads, items)
	if err != nil {
		return nil, err
	}
	stored := make([]*sealedNote, 0, len(items))
	for i, item := range items {
		reservation, err := reservations[i], failures[i]
		if err != nil {
			outcomes[item.index] = ports.CommitOutcome{
				Path: files[item.index].Path, Status: transfer.StorageRejected, FileID: nil, RevID: nil, Head: nil, ExistingFileID: nil,
				Record: transfer.NewEmptyRecord(), Failure: err,
			}
			continue
		}
		item.revision.BlobID = reservation.ID
		if err := r.deps.signRevision(ctx, item.revision); err != nil {
			return nil, err
		}
		stored = append(stored, item)
	}
	return stored, nil
}

func (r *batchRun) putBlob(ctx context.Context, reservation transfer.BlobReservation, body []byte) (transfer.BlobReservation, error) {
	var err error
	if !reservation.IsUsableAt(r.deps.Clock.Now()) {
		if reservation, err = r.reserveOne(ctx, body); err != nil {
			return reservation, err
		}
	}
	err = r.deps.Blobs.PutBlob(ctx, reservation, body)
	if storageError, isStorage := errors.AsType[transfer.StorageError](err); !isStorage || !storageError.IsAccessDenied() || reservation.IsUsableAt(r.deps.Clock.Now()) {
		return reservation, err
	}
	if reservation, err = r.reserveOne(ctx, body); err != nil {
		return reservation, err
	}
	return reservation, r.deps.Blobs.PutBlob(ctx, reservation, body)
}

func (r *batchRun) reserveOne(ctx context.Context, body []byte) (transfer.BlobReservation, error) {
	uploads, err := r.deps.Blobs.ReserveBlobs(ctx, r.in.Vault.ID, []uint64{uint64(len(body))})
	if err != nil {
		return transfer.BlobReservation{}, fmt.Errorf("reserve a blob: %w", err)
	}
	if len(uploads) != 1 {
		return transfer.BlobReservation{}, fmt.Errorf("reserve a blob: the server made %d reservations for one", len(uploads))
	}
	return uploads[0], nil
}

func (r *batchRun) commit(ctx context.Context, items []*sealedNote, files []transfer.File, outcomes []ports.CommitOutcome) error {
	for len(items) > 0 {
		revisions := make([]*note.Revision, len(items))
		for i, item := range items {
			revisions[i] = item.revision
		}
		response, err := r.deps.Revisions.Commit(ctx, r.in.Vault.ID, revisions)
		if err != nil {
			return err
		}
		if response.IsCommitted {
			if len(response.Revisions) != len(items) {
				return fmt.Errorf("%w: %d stored revisions for %d items", errUnexpectedAnswer, len(response.Revisions), len(items))
			}
			r.recordCommitted(items, files, outcomes, response.Revisions)
			return nil
		}
		var rest []*sealedNote
		rest, err = r.recordConflicts(items, files, outcomes, response.Conflicts)
		if err != nil {
			return err
		}
		if len(rest) == len(items) {
			return errUnexpectedAnswer
		}
		items = rest
	}
	return nil
}

func (r *batchRun) recordCommitted(items []*sealedNote, files []transfer.File, outcomes []ports.CommitOutcome, stored []*note.StoredRevision) {
	for i, item := range items {
		item.record.HeadRev, item.record.BlobID = stored[i].GetID(), item.revision.BlobID
		outcomes[item.index] = ports.CommitOutcome{
			Path: files[item.index].Path, Status: transfer.Committed, FileID: item.revision.FileID, RevID: stored[i].GetID(),
			Head: nil, ExistingFileID: nil, Record: item.record, Failure: nil,
		}
	}
}

func (r *batchRun) recordConflicts(items []*sealedNote, files []transfer.File, outcomes []ports.CommitOutcome, conflicts []note.RevisionConflict) ([]*sealedNote, error) {
	if len(conflicts) == 0 {
		return nil, errUnexpectedAnswer
	}
	var rest []*sealedNote
	for _, item := range items {
		conflict := findConflict(conflicts, item.revision.FileID)
		if conflict == nil {
			rest = append(rest, item)
			continue
		}
		status := getStatus(conflict.Kind)
		outcomes[item.index] = r.settleClash(ports.CommitOutcome{
			Path: files[item.index].Path, Status: status, FileID: item.revision.FileID, RevID: nil,
			Head: conflict.Head, ExistingFileID: conflict.ExistingFileID, Record: transfer.NewEmptyRecord(), Failure: nil,
		})
	}
	return rest, nil
}

func (r *batchRun) settleClash(outcome ports.CommitOutcome) ports.CommitOutcome {
	if outcome.Status != transfer.PathTaken || outcome.Head == nil || outcome.Head.Revision == nil {
		return outcome
	}
	head := outcome.Head.Revision
	key, isKnown := r.in.Vault.GetKey(head.Epoch)
	if !isKnown {
		return outcome
	}
	meta, err := r.deps.Metas.OpenVaultMeta(key, r.in.Vault.ID, head.FileID, head.EncryptedMeta)
	if err == nil && note.IsCaseClash(outcome.Path, meta.Path) {
		outcome.Status = transfer.CaseClash
	}
	return outcome
}

func findConflict(conflicts []note.RevisionConflict, fileID []byte) *note.RevisionConflict {
	for i := range conflicts {
		if bytes.Equal(conflicts[i].FileID, fileID) {
			return &conflicts[i]
		}
	}
	return nil
}

func getStatus(kind note.ConflictKind) transfer.CommitStatus {
	switch kind {
	case note.ConflictPathTaken:
		return transfer.PathTaken
	case note.ConflictShareEpoch:
		return transfer.StaleEpoch
	default:
		return transfer.ParentMismatch
	}
}

func (r *batchRun) sealMeta(path string, fileID []byte, meta note.Meta) (sealedMeta, error) {
	root, isShared := share.FindRootOf(r.in.Shares, path)
	if !isShared {
		newest := r.in.Vault.GetNewest()
		encoded, err := r.deps.Metas.SealVaultMeta(r.deps.Random, newest.Key, r.in.Vault.ID, fileID, meta)
		return sealedMeta{encoded: encoded, shareID: nil, epoch: newest.Epoch}, err
	}
	key, isKnown := root.GetKey()
	if !isKnown {
		return sealedMeta{}, errNoShareKey
	}
	meta.Path, _ = share.GetRelativePath(root.Folder, path)
	encoded, err := r.deps.Metas.SealShareMeta(r.deps.Random, key, root.ID, fileID, root.Epoch, meta)
	return sealedMeta{encoded: encoded, shareID: root.ID, epoch: root.Epoch}, err
}

// blobsInFlight is how many bodies of a batch go to the bucket at once. One stream is bound by the round trip, and the
// bodies of a batch are in memory already.
const blobsInFlight = 8

// putBlobs uploads the bodies of a batch several at a time. It returns the reservation each body went to, the refusal
// of the storage for each body it refused, and the first other failure, which stops the uploads still running.
func (r *batchRun) putBlobs(ctx context.Context, uploads []transfer.BlobReservation, items []*sealedNote) ([]transfer.BlobReservation, []error, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	reservations, rejections := make([]transfer.BlobReservation, len(items)), make([]error, len(items))
	slots := make(chan struct{}, blobsInFlight)
	var running sync.WaitGroup
	for i, item := range items {
		if !takeSlot(ctx, slots) {
			break
		}
		running.Go(func() {
			defer func() { <-slots }()
			reservation, err := r.putBlob(ctx, uploads[i], item.blob)
			switch {
			case err == nil:
				reservations[i] = reservation
				r.addSentBytes(int64(len(item.blob)))
			case transfer.IsRejectedByStorage(err):
				rejections[i] = err
			default:
				cancel(err)
			}
		})
	}
	running.Wait()
	return reservations, rejections, context.Cause(ctx)
}

func takeSlot(ctx context.Context, slots chan struct{}) bool {
	select {
	case slots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

func (r *batchRun) addSentBytes(n int64) {
	if r.deps.Sent != nil {
		r.deps.Sent.AddSentBytes(r.in.VaultID, n)
	}
}
