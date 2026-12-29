package restore

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainrestore "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const batchSize = 100

// RecoverVault sends the notes of one vault the server lost or holds in an older state, and writes the epoch id to
// the link only after the last note was examined.
type RecoverVault struct{ deps VaultDeps }

// NewRecoverVault returns the use case over the dependencies.
func NewRecoverVault(deps VaultDeps) *RecoverVault { return &RecoverVault{deps: deps} }

// recovery is one run over one vault.
type recovery struct {
	store      State
	files      LocalFiles
	send       Sender
	unrestored ports.UnrestoredFiles
	clock      ports.Clock
	target     ports.RecoveryTarget
	link       *vaultlink.Link
	hashes     map[string]string
	absent     map[string]bool
	removed    []vaultlink.RemovedFile
	lost       []domainrestore.UnrestoredFile
}

// Execute runs the recovery of the vault, continuing what an earlier run left in the link. The content of this
// device is the truth: a note of the device is never replaced by the one of the server.
func (u *RecoverVault) Execute(ctx context.Context, id domain.VaultID) error {
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, u.deps.Crypto, link)
	if err != nil {
		return err
	}
	vault := transfer.Vault{ID: remote, Key: [32]byte(keys[0].Key), Later: nil}
	for _, key := range keys[1:] {
		vault.Later = append(vault.Later, transfer.EpochKey{Epoch: key.Epoch, Key: [32]byte(key.Key)})
	}
	records, found, err := u.readSides(ctx, id, vault)
	if err != nil {
		return err
	}
	if err := u.checkEpoch(ctx, found.EpochID); err != nil {
		return err
	}
	if err := u.markMissingBlobs(ctx, remote, found, records); err != nil {
		return err
	}
	shares, err := u.deps.Shares.Execute(ctx, id)
	if err != nil {
		return err
	}
	run := u.newRecovery(ports.RecoveryTarget{VaultID: id, Vault: vault, Shares: shares, Records: transfer.NewTable(records)}, &link)
	if err := run.readHashes(ctx, found); err != nil {
		return err
	}
	known := listKnownFiles(run.target.Records.List(), link.Removed, run.hashes)
	if err := run.execute(ctx, run.getWork(domainrestore.PlanRecovery(known, found.ByFile, run.hashes))); err != nil {
		return err
	}
	return u.deps.State.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		fresh.RestoreEpochID, fresh.Recovery, fresh.ServerSeq, fresh.HighSeq = found.EpochID, nil, 0, 0
		return nil
	})
}

func (u *RecoverVault) readSides(
	ctx context.Context, id domain.VaultID, vault transfer.Vault,
) ([]transfer.FileRecord, domainrestore.ServerHeads, error) {
	records, err := u.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return nil, domainrestore.ServerHeads{}, err
	}
	if records, err = u.dropInternalRecords(ctx, id, records); err != nil {
		return nil, domainrestore.ServerHeads{}, err
	}
	found, err := u.deps.Heads.Read(ctx, vault)
	if err != nil {
		return nil, domainrestore.ServerHeads{}, err
	}
	for fileID, head := range found.ByFile {
		if transfer.IsInternal(head.Path) {
			delete(found.ByFile, fileID)
		}
	}
	return records, found, nil
}

func (u *RecoverVault) dropInternalRecords(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) ([]transfer.FileRecord, error) {
	notes := transfer.GetNoteRecords(records)
	if len(notes) == len(records) {
		return records, nil
	}
	return notes, u.deps.State.WriteRecords(ctx, id, notes)
}

func (u *RecoverVault) newRecovery(target ports.RecoveryTarget, link *vaultlink.Link) *recovery {
	return &recovery{
		store: u.deps.State, files: u.deps.Files, send: u.deps.Send, unrestored: u.deps.Unrestored, clock: u.deps.Clock, target: target, link: link,
		hashes: nil, absent: nil, removed: nil, lost: nil,
	}
}

func (r *recovery) readHashes(ctx context.Context, found domainrestore.ServerHeads) error {
	paths := map[string]bool{}
	for _, record := range r.target.Records.List() {
		paths[record.Path] = true
	}
	for _, head := range found.ByFile {
		if head.Path != "" {
			paths[head.Path] = true
		}
	}
	var err error
	r.hashes, r.absent, err = r.files.ReadHashes(ctx, r.target.VaultID, paths)
	return err
}

func listKnownFiles(records []transfer.FileRecord, removed []vaultlink.RemovedFile, hashes map[string]string) []domainrestore.SyncedFile {
	known := make([]domainrestore.SyncedFile, len(records), len(records)+len(removed))
	for i, record := range records {
		known[i] = domainrestore.SyncedFile{FileID: record.FileID, Path: record.Path, BaseHash: record.BaseHash, HeadRev: record.HeadRev, Version: record.Version}
	}
	for _, gone := range removed {
		_, isLocal := hashes[gone.Path]
		isKnown := slices.ContainsFunc(records, func(one transfer.FileRecord) bool { return bytes.Equal(one.FileID, gone.FileID) })
		if !isLocal && !isKnown {
			known = append(known, domainrestore.SyncedFile{FileID: gone.FileID, Path: gone.Path, BaseHash: "", HeadRev: gone.HeadRev, Version: gone.Version})
		}
	}
	return known
}

func (r *recovery) getWork(plan []domainrestore.Action) []domainrestore.Action {
	var work []domainrestore.Action
	for _, action := range plan {
		isWork := action.Kind == domainrestore.Send || action.Kind == domainrestore.Recreate ||
			action.Kind == domainrestore.Tombstone || action.Kind == domainrestore.Adopt
		if isWork && r.link.IsRecoveryPending(action.FileID) {
			work = append(work, action)
		}
	}
	return work
}

func (r *recovery) execute(ctx context.Context, work []domainrestore.Action) error {
	if r.link.Recovery == nil {
		pending := make([][]byte, len(work))
		for i, action := range work {
			pending[i] = action.FileID
		}
		r.link.Recovery = &vaultlink.RecoveryProgress{Pending: pending}
		err := r.store.UpdateLink(ctx, r.target.VaultID, func(fresh *vaultlink.Link) error {
			fresh.Recovery = &vaultlink.RecoveryProgress{Pending: slices.Clone(pending)}
			return nil
		})
		if err != nil {
			return err
		}
	}
	for start := 0; start < len(work); start += batchSize {
		batch := work[start:min(start+batchSize, len(work))]
		if err := r.executeBatch(ctx, batch); err != nil {
			return err
		}
		if err := r.finish(ctx, batch); err != nil {
			return err
		}
	}
	return nil
}

func (r *recovery) finish(ctx context.Context, batch []domainrestore.Action) error {
	if err := r.store.WriteRecords(ctx, r.target.VaultID, r.target.Records.List()); err != nil {
		return err
	}
	if err := r.writeLost(ctx); err != nil {
		return err
	}
	isDone := func(id []byte) bool {
		return slices.ContainsFunc(batch, func(action domainrestore.Action) bool { return bytes.Equal(action.FileID, id) })
	}
	r.link.Recovery.Pending = slices.DeleteFunc(r.link.Recovery.Pending, isDone)
	removed := r.removed
	r.removed = nil
	return r.store.UpdateLink(ctx, r.target.VaultID, func(fresh *vaultlink.Link) error {
		if fresh.Recovery != nil {
			fresh.Recovery.Pending = slices.DeleteFunc(fresh.Recovery.Pending, isDone)
		}
		for _, one := range removed {
			fresh.AddRemoved(one)
		}
		return nil
	})
}

func (r *recovery) executeBatch(ctx context.Context, batch []domainrestore.Action) error {
	var files []transfer.File
	var removals []transfer.FileRecord
	for _, action := range batch {
		switch action.Kind {
		case domainrestore.Adopt:
			r.target.Records.Set(r.getAdoptedRecord(action))
		case domainrestore.Send, domainrestore.Recreate:
			if r.absent[action.Path] {
				r.addLost(action)
				continue
			}
			file, isThere, err := r.files.ReadFile(ctx, r.target.VaultID, action)
			if err != nil {
				return err
			}
			if isThere {
				files = append(files, file)
			}
		case domainrestore.Tombstone:
			removals = append(removals, r.getRemoval(action))
		case domainrestore.Keep, domainrestore.Pull:
		}
	}
	if err := r.send.Send(ctx, r.target, files); err != nil {
		return err
	}
	removed, err := r.send.Remove(ctx, r.target, removals)
	r.addRemoved(removed)
	return err
}

func (r *recovery) addRemoved(removed []vaultlink.RemovedFile) {
	for _, one := range removed {
		r.link.AddRemoved(one)
	}
	r.removed = append(r.removed, removed...)
}

func (r *recovery) addLost(action domainrestore.Action) {
	lost := domainrestore.UnrestoredFile{
		FileID: action.FileID, Path: action.Path, HeadRev: r.getRecord(action.FileID).HeadRev, RecordedAt: r.clock.Now().Unix(),
		ServerRev: action.ParentRev, ServerVersion: action.ParentVersion,
	}
	r.lost = append(r.lost, lost)
}

func (r *recovery) writeLost(ctx context.Context) error {
	if len(r.lost) == 0 {
		return nil
	}
	files, err := r.unrestored.ReadUnrestoredFiles(ctx, r.target.VaultID)
	if err != nil {
		return err
	}
	for _, lost := range r.lost {
		files = slices.DeleteFunc(files, func(one domainrestore.UnrestoredFile) bool { return bytes.Equal(one.FileID, lost.FileID) })
		files = append(files, lost)
	}
	r.lost = nil
	return r.unrestored.WriteUnrestoredFiles(ctx, r.target.VaultID, files)
}

func (r *recovery) getAdoptedRecord(action domainrestore.Action) transfer.FileRecord {
	record := r.getRecord(action.FileID)
	record.FileID, record.Path, record.BaseHash, record.HeadRev, record.Version = action.FileID, action.Path, r.hashes[action.Path], action.ParentRev, action.ParentVersion
	return record
}

func (r *recovery) getRemoval(action domainrestore.Action) transfer.FileRecord {
	record := r.getRecord(action.FileID)
	record.FileID, record.Path, record.HeadRev, record.Version = action.FileID, action.Path, action.ParentRev, action.ParentVersion
	return record
}

func (r *recovery) getRecord(fileID []byte) transfer.FileRecord {
	if record, isKnown := r.target.Records.Get(fileID); isKnown {
		return record
	}
	return transfer.NewEmptyRecord()
}

func (u *RecoverVault) checkEpoch(ctx context.Context, claimed []byte) error {
	if len(claimed) == 0 {
		return nil
	}
	id, err := u.deps.Epochs.GetRestoreID(ctx)
	if err != nil {
		return err
	}
	if id == nil || !bytes.Equal(id, claimed) {
		return fmt.Errorf("%w: the epoch id of the changes is not the one of the announcement", ErrEpochUntrusted)
	}
	return nil
}
