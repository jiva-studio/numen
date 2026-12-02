package pull

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
)

// removal is a file another computer removed, waiting for the guard. revID and version are of the signed removal.
type removal struct {
	record   transfer.FileRecord
	stat     domain.FileStat
	revID    []byte
	version  uint64
	isListed bool
}

func getBaseline(stat domain.FileStat, isListed bool) *domain.FileStat {
	if isListed {
		return nil
	}
	return &stat
}

func (r *run) applyDeletion(ctx context.Context, stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) error {
	version := stored.Revision.FileVersion
	if !isKnown {
		if version > r.link.GetFloor(stored.Revision.FileID) {
			r.link.AddRetired(vaultlink.CreateRetiredFile(stored.Revision.FileID, version, r.deps.Clock.Now()))
		}
		return nil
	}
	hash, stat, isListed, err := r.readLocal(ctx, record.Path)
	isNotAFile := errors.Is(err, host.ErrNotANote)
	if err != nil && !isNotAFile {
		return err
	}
	switch {
	case hash == "" || isNotAFile:
		r.removeRecord(record.FileID)
		r.link.AddRetired(vaultlink.CreateRetiredFile(record.FileID, version, r.deps.Clock.Now()))
	case hash != record.BaseHash:
		record.HeadRev, record.Version = stored.ID, version
		r.setRecord(record)
	default:
		return r.queueRemoval(removal{record: record, stat: stat, revID: stored.ID, version: version, isListed: isListed}, stored.Seq)
	}
	return nil
}

func (r *run) settleRemovals(ctx context.Context) error {
	candidates := make([]transfer.Removal, len(r.removals))
	for i, one := range r.removals {
		candidates[i] = transfer.Removal{FileID: one.record.FileID, Path: one.record.Path, BaseHash: one.record.BaseHash, RevID: one.revID}
	}
	verdict, err := r.deps.Guard.Execute(ctx, transfer.GuardInput{
		Vault: r.in.VaultID, Direction: transfer.DirectionApply, Candidates: candidates, Tracked: len(r.records),
	})
	if err != nil || verdict == transfer.Pause || len(r.removals) == 0 {
		return err
	}
	for _, one := range r.removals {
		if err := r.settleRemoval(ctx, one, verdict == transfer.Keep); err != nil {
			return err
		}
	}
	r.removals = nil
	return r.save(ctx)
}

func (r *run) settleRemoval(ctx context.Context, one removal, isKept bool) error {
	if !isKept {
		_, err := r.moves.RemoveFile(ctx, one.record.Path, getBaseline(one.stat, one.isListed))
		if err == nil || errors.Is(err, host.ErrNotExist) {
			r.removeRecord(one.record.FileID)
			r.link.AddRetired(vaultlink.CreateRetiredFile(one.record.FileID, one.version, r.deps.Clock.Now()))
			return nil
		}
		if !errors.Is(err, host.ErrStale) {
			return err
		}
	}
	one.record.HeadRev, one.record.Version = one.revID, one.version
	if isKept {
		one.record.BaseHash = ""
	}
	r.setRecord(one.record)
	return nil
}

func (r *run) queueRemoval(one removal, seq uint64) error {
	if err := checkRoom(len(r.removals)); err != nil {
		return err
	}
	if len(r.removals) == 0 || seq < r.removalSeq {
		r.removalSeq = seq
	}
	r.removals = append(r.removals, one)
	return nil
}
