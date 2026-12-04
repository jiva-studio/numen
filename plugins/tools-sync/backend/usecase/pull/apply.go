package pull

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// KeyRollback is the health item of a revision from the server that is older than the head this device holds.
const KeyRollback = "rollback-detected"

const maxHeldChanges = 100_000

var errBlobMissing = errors.New("the server has no blob for a revision")

type run struct {
	deps    Deps
	in      ports.PullInput
	files   ports.Files
	moves   ports.Transfers
	remote  []byte
	keys    []vaultlink.VaultKey
	link    vaultlink.Link
	records []transfer.FileRecord
	result  restore.PullResult
	holdSeq uint64
	isHeld  bool
	next    uint64
	listed  map[string]string

	removals   []removal
	removalSeq uint64
	isListing  bool
	rolledBack []string
	jumped     []string
	failures   []error
	unsaved    []string
	retries    *Retries
	unrestored []restore.UnrestoredFile
}

func (r *run) applyPage(ctx context.Context, page []*note.StoredRevision) error {
	if err := r.applyFolderMoves(ctx, page); err != nil {
		return err
	}
	for _, stored := range page {
		err := r.apply(ctx, stored)
		if err == nil {
			continue
		}
		if refusal, isRefused := getRefusal(ctx, err); isRefused {
			if err := checkRoom(len(r.unsaved)); err != nil {
				return err
			}
			r.skipFile(stored, refusal)
			continue
		}
		if !isBlobFailure(err) {
			return err
		}
		if err := checkRoom(len(r.failures)); err != nil {
			return err
		}
		r.hold(stored.Seq)
		r.failures = append(r.failures, err)
	}
	return nil
}

func (r *run) apply(ctx context.Context, stored *note.StoredRevision) error {
	meta, isVerified := r.verify(stored)
	if !isVerified {
		return nil
	}
	rev := stored.Revision
	record, isKnown := r.getRecord(rev.FileID)
	if r.isKnownHead(stored, record, isKnown) {
		return nil
	}
	if isJump(rev, r.link.GetFloor(rev.FileID), record, isKnown) {
		return r.skipJump(stored, meta)
	}
	if (isKnown || !rev.IsDeleted) && r.isRegressed(rev, record, isKnown) {
		return r.recordRollback(meta, rev)
	}
	if rev.IsDeleted {
		return r.applyDeletion(ctx, stored, record, isKnown)
	}
	if r.isWaiting(stored) {
		r.keepUnsaved(stored, meta.Path)
		return nil
	}
	if err := r.applyContent(ctx, stored, meta, record, isKnown); err != nil {
		return err
	}
	r.retries.forget(r.getRetryKey(stored))
	return nil
}

func (r *run) applyContent(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) error {
	local, stat, isListed, err := r.readLocal(ctx, meta.Path)
	if err != nil {
		return refuseNotANote(meta.Path, err)
	}
	if isKnown && record.Path != meta.Path && isMetadataOnly(stored.Revision, record, meta) {
		isHandled, err := r.applyMove(ctx, stored, meta, record, local, stat)
		if isHandled || err != nil {
			return err
		}
	}
	switch note.Decide(local, record.BaseHash, meta.Hash) {
	case note.Adopt:
		return r.adopt(ctx, stored, meta, record, isKnown)
	case note.Download:
		if r.isLazy(meta, isListed) {
			return r.list(ctx, listEntry{stored: stored, meta: meta, previous: record, local: local, isListed: isListed, isKnown: isKnown})
		}
		return r.download(ctx, stored, meta, stat, local == "")
	case note.Conflict:
	}
	return r.resolve(ctx, stored, meta, local, stat)
}

func (r *run) adopt(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) error {
	record, err := r.makeRecord(ctx, stored, meta, previous, isKnown)
	if err != nil {
		return err
	}
	return r.setContentRecord(ctx, record, previous, isKnown)
}

func (r *run) setContentRecord(ctx context.Context, record, previous transfer.FileRecord, isKnown bool) error {
	if isKnown && previous.Path != record.Path &&
		(previous.BaseHash != record.BaseHash || !bytes.Equal(previous.BlobID, record.BlobID)) {
		localPath, err := r.replacePreviousPath(ctx, previous, record.Path)
		if err != nil {
			return err
		}
		record.Path = localPath
	}
	r.setRecord(record)
	return nil
}

func (r *run) replacePreviousPath(ctx context.Context, previous transfer.FileRecord, target string) (string, error) {
	hash, stat, isListed, err := r.readLocal(ctx, previous.Path)
	if errors.Is(err, host.ErrNotANote) {
		return target, nil
	}
	if err != nil || isListed || hash == "" {
		return target, err
	}
	isEquivalent := note.GetPathKey(previous.Path) == note.GetPathKey(target)
	isClaimed, err := r.hasPreviousPathClaim(ctx, previous, stat, target, isEquivalent)
	if isClaimed || err != nil {
		return target, err
	}

	if isEquivalent {
		localPath, err := r.moveAlias(ctx, previous.Path, target)
		if localPath != "" || err != nil {
			return localPath, err
		}
	}
	if hash != previous.BaseHash {
		return target, nil
	}
	return target, r.removeFileAtBaseline(ctx, previous.Path, stat)
}

func (r *run) removeFileAtBaseline(ctx context.Context, path string, baseline domain.FileStat) error {
	_, err := r.moves.RemoveFile(ctx, path, &baseline)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrNotANote) || errors.Is(err, host.ErrStale) {
		return nil
	}
	return err
}

func (r *run) hasPreviousPathClaim(ctx context.Context, previous transfer.FileRecord, baseline domain.FileStat, target string, isEquivalent bool) (bool, error) {
	pathKey := note.GetPathKey(previous.Path)
	for _, record := range r.records {
		if bytes.Equal(record.FileID, previous.FileID) || note.GetPathKey(record.Path) != pathKey {
			continue
		}
		if record.Path == previous.Path || isEquivalent && record.Path == target {
			return true, nil
		}
		isMatch, err := r.isPreviousFileMatch(ctx, record.Path, baseline)
		if isMatch || err != nil {
			return isMatch, err
		}
	}
	return false, nil
}

func (r *run) isPreviousFileMatch(ctx context.Context, path string, baseline domain.FileStat) (bool, error) {
	hash, stat, isListed, err := r.readLocal(ctx, path)
	if errors.Is(err, host.ErrNotANote) {
		return false, nil
	}
	return err == nil && !isListed && hash == baseline.Hash && stat.IsUnchanged(baseline), err
}

func (r *run) moveAlias(ctx context.Context, from, to string) (string, error) {
	baseline, err := r.files.StatFile(ctx, to)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrFileAbsent) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, err = r.moves.MoveFile(ctx, from, to, &baseline)
	switch {
	case errors.Is(err, host.ErrAlreadyExists), errors.Is(err, host.ErrNotExist):
		return "", nil
	case errors.Is(err, host.ErrStale):
		return from, nil
	case errors.Is(err, host.ErrNotANote):
		return to, nil
	case err != nil:
		return "", err
	}
	return path.Join(path.Dir(from), path.Base(to)), nil
}

func isMetadataOnly(rev *note.Revision, record transfer.FileRecord, meta note.Meta) bool {
	return len(record.BlobID) > 0 && bytes.Equal(rev.BlobID, record.BlobID) && meta.Hash == record.BaseHash
}

func (r *run) addConflict(path string, seq uint64) {
	if !slices.Contains(r.result.Conflicts, path) {
		r.result.Conflicts = append(r.result.Conflicts, path)
	}
	r.hold(seq)
}

func (r *run) verify(stored *note.StoredRevision) (note.Meta, bool) {
	meta, err := r.check(stored)
	if errors.Is(err, errUnknownShare) || errors.Is(err, errUnknownEpoch) {
		r.hold(stored.Seq)
	}
	if err != nil {
		r.result.Unverified++
		return note.Meta{}, false
	}
	return meta, true
}

var errUnknownShare = errors.New("the revision belongs to a share this device does not know")

var errUnknownEpoch = errors.New("the revision is sealed with a key epoch this device has not fetched")

func (r *run) checkSharedRevision(stored *note.StoredRevision) (note.Meta, error) {
	rev := stored.Revision
	root, isFound := share.FindRootByID(r.in.Shares, rev.ShareRootID)
	if !isFound {
		return note.Meta{}, errUnknownShare
	}
	if err := note.CheckStoredRevision(stored, r.remote, r.in.IsAuthor, r.deps.Format); err != nil || rev.IsDeleted {
		return note.Meta{}, err
	}
	key, isKnown := root.Keys.Get(rev.Epoch)
	if !isKnown {
		return note.Meta{}, errUnknownEpoch
	}
	meta, err := share.OpenMeta[note.Meta](key, root.ID, rev.FileID, rev.Epoch, rev.EncryptedMeta)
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

func (r *run) check(stored *note.StoredRevision) (note.Meta, error) {
	if stored == nil || stored.Revision == nil {
		return note.Meta{}, note.ErrUnverified
	}
	rev := stored.Revision
	if len(rev.ShareRootID) > 0 {
		return r.checkSharedRevision(stored)
	}
	key, isKnown := r.getKey(rev.Epoch)
	if !isKnown && !rev.IsDeleted {
		return note.Meta{}, errUnknownEpoch
	}
	return note.OpenStoredRevision(key, stored, r.remote, r.in.IsAuthor, r.deps.Format)
}

func (r *run) readLocal(ctx context.Context, path string) (hash string, stat domain.FileStat, isListed bool, err error) {
	stat, err = r.files.StatFile(ctx, path)
	if errors.Is(err, host.ErrNotExist) {
		return "", domain.FileStat{}, false, nil
	}
	if errors.Is(err, host.ErrFileAbsent) {
		hash, err = r.getListedHash(ctx, path)
		return hash, domain.FileStat{}, err == nil, err
	}
	if err != nil {
		return "", domain.FileStat{}, false, err
	}
	return stat.Hash, stat, false, nil
}

func (r *run) getRecord(fileID []byte) (transfer.FileRecord, bool) {
	at := slices.IndexFunc(r.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
	if at < 0 {
		return transfer.FileRecord{}, false
	}
	return r.records[at], true
}

func (r *run) setRecord(record transfer.FileRecord) {
	at := slices.IndexFunc(r.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, record.FileID) })
	if at < 0 {
		r.records = append(r.records, record)
		return
	}
	r.records[at] = record
}

func (r *run) removeRecord(fileID []byte) {
	r.records = slices.DeleteFunc(r.records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, fileID) })
}

func (r *run) makeRecord(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) (transfer.FileRecord, error) {
	rev := stored.Revision
	record := transfer.FileRecord{
		FileID: rev.FileID, Path: meta.Path, BaseHash: meta.Hash, HeadRev: stored.ID, Size: meta.Size, ModifiedAt: meta.MTime,
		Kind: meta.Kind, BlobID: rev.BlobID, BlobHash: rev.BlobHash, BlobSize: rev.BlobSize, SealedKey: nil,
		Version: rev.FileVersion,
	}
	if isKnown && len(previous.SealedKey) > 0 && bytes.Equal(previous.BlobID, rev.BlobID) {
		record.SealedKey = previous.SealedKey
		return record, nil
	}
	sealed, err := r.deps.Crypto.SealData(ctx, note.GetRecordKeyContext(r.remote, rev.FileID), meta.Key)
	if err != nil {
		return transfer.FileRecord{}, fmt.Errorf("seal the key of a revision: %w", err)
	}
	record.SealedKey = sealed
	return record, nil
}

// body is the writing of a file into the vault over the baseline, made ready before the record is moved to the new base.
// A nil baseline writes a file that is not there yet.
type body func(ctx context.Context, baseline *domain.FileStat) error

func (r *run) download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, stat domain.FileStat, isAbsent bool) error {
	rev := stored.Revision
	write, err := r.prepare(ctx, stored, meta)
	if err != nil {
		return r.settleFailure(ctx, stored, meta, err)
	}
	var baseline *domain.FileStat
	if !isAbsent {
		baseline = &stat
	}
	previous, isKnown := r.getRecord(rev.FileID)
	record, err := r.makeRecord(ctx, stored, meta, previous, isKnown)
	if err != nil {
		return err
	}
	if err := write(ctx, baseline); err != nil {
		return r.settleWrite(ctx, stored, meta, err)
	}
	if err := r.setContentRecord(ctx, record, previous, isKnown); err != nil {
		return errors.Join(err, r.deps.Downloads.Forget(ctx, r.in.VaultID, rev.FileID))
	}
	r.result.Applied = append(r.result.Applied, meta.Path)
	return r.deps.Downloads.Forget(ctx, r.in.VaultID, rev.FileID)
}

func (r *run) settleWrite(ctx context.Context, stored *note.StoredRevision, meta note.Meta, err error) error {
	settled := r.settleFailure(ctx, stored, meta, err)
	if settled != nil && errors.Is(settled, err) && ctx.Err() == nil {
		return &fileError{path: meta.Path, cause: err}
	}
	return settled
}

func (r *run) settleFailure(ctx context.Context, stored *note.StoredRevision, meta note.Meta, err error) error {
	rev := stored.Revision
	switch {
	case errors.Is(err, host.ErrStale), errors.Is(err, host.ErrAlreadyExists):
		return r.settleRace(ctx, stored, meta)
	case errors.Is(err, host.ErrHashMismatch), errors.Is(err, transfer.ErrIntegrity):
		r.hold(stored.Seq)
		return errors.Join(r.deps.Downloads.Discard(ctx, r.in.VaultID, rev.FileID), r.deps.Health.Report(ctx, health.Item{
			Key: KeyIntegrity, Severity: health.Error, Text: "A file from the sync server is damaged", Detail: meta.Path, Action: nil,
		}))
	}
	return err
}

func (r *run) prepare(ctx context.Context, stored *note.StoredRevision, meta note.Meta) (body, error) {
	rev := stored.Revision
	if meta.Kind == note.KindMarkdown && meta.Size <= note.SmallFileLimit {
		plain, err := r.fetch(ctx, rev, meta)
		if err != nil {
			return nil, err
		}
		return func(ctx context.Context, baseline *domain.FileStat) error {
			return r.write(ctx, meta.Path, plain, baseline)
		}, nil
	}
	in := transfer.DownloadInput{
		Vault: r.in.VaultID, RemoteID: r.remote, FileID: rev.FileID, Path: meta.Path, BlobID: rev.BlobID, BlobHash: rev.BlobHash,
		BlobSize: rev.BlobSize, Key: [32]byte(meta.Key), Hash: meta.Hash, Size: meta.Size, HeadRev: stored.ID, Baseline: nil,
	}
	name, err := r.deps.Downloads.Execute(ctx, in)
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, baseline *domain.FileStat) error {
		_, err := r.moves.PlaceFile(ctx, name, meta.Path, meta.Hash, baseline)
		return err
	}, nil
}

func (r *run) write(ctx context.Context, path string, plain []byte, baseline *domain.FileStat) error {
	if baseline == nil {
		return r.files.Create(ctx, path, plain)
	}
	_, err := r.files.Write(ctx, path, plain, *baseline)
	return err
}

func (r *run) fetch(ctx context.Context, rev *note.Revision, meta note.Meta) ([]byte, error) {
	blob, err := r.deps.Blobs.GetBlob(ctx, r.remote, rev.BlobID)
	if errors.Is(err, transfer.ErrBlobMissing) {
		return nil, errBlobMissing
	}
	if err != nil {
		return nil, err
	}
	return note.OpenStoredBlob(meta, rev.FileID, rev.BlobHash, blob, r.deps.Opener.Open)
}

func (r *run) getKey(epoch uint32) ([32]byte, bool) {
	at := slices.IndexFunc(r.keys, func(one vaultlink.VaultKey) bool { return one.Epoch == epoch })
	if at < 0 || len(r.keys[at].Key) != 32 {
		return [32]byte{}, false
	}
	return [32]byte(r.keys[at].Key), true
}

func (r *run) isKnownHead(stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) bool {
	if !isKnown {
		return false
	}
	if bytes.Equal(record.HeadRev, stored.ID) {
		return true
	}
	lost, isLost := restore.FindWaitingFile(r.unrestored, record.FileID, record.HeadRev)
	return isLost && bytes.Equal(lost.ServerRev, stored.ID)
}

// isRegressed compares a file a recovery could not send with the head the server held then, not with the version
// the server lost.
func (r *run) isRegressed(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool {
	floor := r.link.GetFloor(rev.FileID)
	if !isKnown {
		return rev.FileVersion <= floor
	}
	if lost, isLost := restore.FindWaitingFile(r.unrestored, record.FileID, record.HeadRev); isLost {
		return rev.FileVersion <= max(floor, lost.ServerVersion)
	}
	return rev.FileVersion <= max(floor, record.Version)
}

func (r *run) recordRollback(meta note.Meta, rev *note.Revision) error {
	if err := checkRoom(len(r.rolledBack)); err != nil {
		return err
	}
	text := meta.Path
	if rev.IsDeleted {
		text = fmt.Sprintf("%x", rev.FileID)
	}
	r.rolledBack = append(r.rolledBack, text)
	return nil
}

func checkRoom(held int) error {
	if held >= maxHeldChanges {
		return note.ErrTooManyPages
	}
	return nil
}

func (r *run) reportRollbacks(ctx context.Context) error {
	if len(r.rolledBack) == 0 {
		return r.deps.Health.Clear(ctx, KeyRollback)
	}
	return r.deps.Health.Report(ctx, health.Item{
		Key: KeyRollback, Severity: health.Error, Text: "The sync server sent an older version of a file", Detail: r.rolledBack[0], Action: nil,
	})
}
