package restore

import (
	"bytes"
	"context"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	domainrestore "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/localfiles"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/recoverystate"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/resend"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/serverheads"
)

const batchSize = 100

// RecoverVault sends the notes of one vault the server lost or holds in an older state, and writes the epoch id to
// the link only after the last note was examined.
type RecoverVault struct {
	heads      serverheads.Reader
	epochs     ports.Epochs
	blobs      ports.BlobLocations
	crypto     ports.Crypto
	host       ports.Host
	state      State
	commit     resend.Committer
	remove     resend.Remover
	clock      ports.Clock
	unrestored ports.UnrestoredFiles
	shares     SharesReader
}

// NewRecoverVault returns the use case over the dependencies.
func NewRecoverVault(deps VaultDeps) *RecoverVault {
	return &RecoverVault{
		heads: serverheads.NewReader(deps.Heads), epochs: deps.Epochs, blobs: deps.Blobs, crypto: deps.Crypto, host: deps.Host, state: deps.State,
		commit: deps.Commit, remove: deps.Remove, clock: deps.Clock, unrestored: deps.Unrestored, shares: deps.Shares,
	}
}

// recovery is one run over one vault.
type recovery struct {
	state      *recoverystate.State
	files      *localfiles.Reader
	sender     *resend.Sender
	store      State
	unrestored ports.UnrestoredFiles
	clock      ports.Clock
	id         domain.VaultID
	hashes     map[string]string
	lost       []domainrestore.UnrestoredFile
}

// Execute runs the recovery of the vault, continuing what an earlier run left in the link. The content of this
// device is the truth: a note of the device is never replaced by the one of the server.
func (u *RecoverVault) Execute(ctx context.Context, id domain.VaultID) error {
	link, err := u.state.ReadLink(ctx, id)
	if err != nil {
		return err
	}
	remote, err := hex.DecodeString(link.RemoteVaultID)
	if err != nil {
		return fmt.Errorf("read the remote id of the link: %w", err)
	}
	keys, err := vaultlink.OpenKeys(ctx, u.crypto, link)
	if err != nil {
		return err
	}
	vault := transfer.Vault{ID: remote, Key: [32]byte(keys[0].Key), Later: nil}
	for _, key := range keys[1:] {
		vault.Later = append(vault.Later, transfer.EpochKey{Epoch: key.Epoch, Key: [32]byte(key.Key)})
	}
	records, err := u.state.ReadRecords(ctx, id)
	if err != nil {
		return err
	}
	found, err := u.heads.Read(ctx, vault)
	if err != nil {
		return err
	}
	if err := u.checkEpoch(ctx, found.EpochID); err != nil {
		return err
	}
	if err := u.markMissingBlobs(ctx, remote, found, records); err != nil {
		return err
	}
	shares, err := u.shares.Execute(ctx, id)
	if err != nil {
		return err
	}
	run := u.newRecovery(resend.Target{VaultID: id, Vault: vault, Shares: shares}, recoverystate.New(link, records))
	if run.hashes, err = run.readHashes(ctx, found); err != nil {
		return err
	}
	work := run.getWork(domainrestore.PlanRecovery(run.state.ListKnownFiles(run.hashes), found.ByFile, run.hashes))
	if err := run.execute(ctx, work); err != nil {
		return err
	}
	return u.state.UpdateLink(ctx, id, func(fresh *vaultlink.Link) error {
		fresh.RestoreEpochID, fresh.Recovery, fresh.ServerSeq, fresh.HighSeq = found.EpochID, nil, 0, 0
		return nil
	})
}

func (u *RecoverVault) newRecovery(target resend.Target, state *recoverystate.State) *recovery {
	sending := resend.Deps{Commit: u.commit, Remove: u.remove, Records: u.state, Clock: u.clock}
	return &recovery{
		state: state, files: localfiles.NewReader(u.host, target.VaultID), sender: resend.NewSender(sending, target, state), store: u.state,
		unrestored: u.unrestored, clock: u.clock, id: target.VaultID, hashes: nil, lost: nil,
	}
}

func (r *recovery) readHashes(ctx context.Context, found serverheads.Heads) (map[string]string, error) {
	paths := map[string]bool{}
	for _, record := range r.state.ListRecords() {
		paths[record.Path] = true
	}
	for _, head := range found.ByFile {
		if head.Path != "" {
			paths[head.Path] = true
		}
	}
	return r.files.ReadHashes(ctx, paths)
}

func (r *recovery) getWork(plan []domainrestore.Action) []domainrestore.Action {
	var work []domainrestore.Action
	for _, action := range plan {
		isWork := action.Kind == domainrestore.Send || action.Kind == domainrestore.Recreate ||
			action.Kind == domainrestore.Tombstone || action.Kind == domainrestore.Adopt
		if isWork && r.state.IsPending(action.FileID) {
			work = append(work, action)
		}
	}
	return work
}

func (r *recovery) execute(ctx context.Context, work []domainrestore.Action) error {
	if !r.state.HasProgress() {
		pending := make([][]byte, len(work))
		for i, action := range work {
			pending[i] = action.FileID
		}
		r.state.StartProgress(pending)
		err := r.store.UpdateLink(ctx, r.id, func(fresh *vaultlink.Link) error {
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
	if err := r.store.WriteRecords(ctx, r.id, r.state.ListRecords()); err != nil {
		return err
	}
	if err := r.writeLost(ctx); err != nil {
		return err
	}
	isDone := func(id []byte) bool {
		return slices.ContainsFunc(batch, func(action domainrestore.Action) bool { return bytes.Equal(action.FileID, id) })
	}
	r.state.FinishPending(isDone)
	removed := r.state.TakeRemoved()
	return r.store.UpdateLink(ctx, r.id, func(fresh *vaultlink.Link) error {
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
			r.state.SetRecord(r.getAdoptedRecord(action))
		case domainrestore.Send, domainrestore.Recreate:
			if r.files.IsAbsent(action.Path) {
				r.addLost(action)
				continue
			}
			file, isThere, err := r.files.ReadFile(ctx, action)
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
	if err := r.sender.Send(ctx, files); err != nil {
		return err
	}
	return r.sender.Remove(ctx, removals)
}

func (r *recovery) addLost(action domainrestore.Action) {
	lost := domainrestore.UnrestoredFile{
		FileID: action.FileID, Path: action.Path, HeadRev: r.state.GetRecord(action.FileID).HeadRev, RecordedAt: r.clock.Now().Unix(),
		ServerRev: action.ParentRev, ServerVersion: action.ParentVersion,
	}
	r.lost = append(r.lost, lost)
}

func (r *recovery) writeLost(ctx context.Context) error {
	if len(r.lost) == 0 {
		return nil
	}
	files, err := r.unrestored.ReadUnrestoredFiles(ctx, r.id)
	if err != nil {
		return err
	}
	for _, lost := range r.lost {
		files = slices.DeleteFunc(files, func(one domainrestore.UnrestoredFile) bool { return bytes.Equal(one.FileID, lost.FileID) })
		files = append(files, lost)
	}
	r.lost = nil
	return r.unrestored.WriteUnrestoredFiles(ctx, r.id, files)
}

func (r *recovery) getAdoptedRecord(action domainrestore.Action) transfer.FileRecord {
	record := r.state.GetRecord(action.FileID)
	record.FileID, record.Path, record.BaseHash, record.HeadRev, record.Version = action.FileID, action.Path, r.hashes[action.Path], action.ParentRev, action.ParentVersion
	return record
}

func (r *recovery) getRemoval(action domainrestore.Action) transfer.FileRecord {
	record := r.state.GetRecord(action.FileID)
	record.FileID, record.Path, record.HeadRev, record.Version = action.FileID, action.Path, action.ParentRev, action.ParentVersion
	return record
}

func (u *RecoverVault) checkEpoch(ctx context.Context, claimed []byte) error {
	if len(claimed) == 0 {
		return nil
	}
	id, err := u.epochs.GetRestoreID(ctx)
	if err != nil {
		return err
	}
	if id == nil || !bytes.Equal(id, claimed) {
		return fmt.Errorf("%w: the epoch id of the changes is not the one of the announcement", ErrEpochUntrusted)
	}
	return nil
}
