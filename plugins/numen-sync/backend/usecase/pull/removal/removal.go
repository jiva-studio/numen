// Package removal applies the files another computer removed: a file this device changed stays, an unchanged one
// waits for the guard of the pass before it is removed here.
package removal

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Guard reports whether a pass may remove files in the vault.
type Guard interface {
	Execute(ctx context.Context, in transfer.GuardInput) (transfer.Verdict, error)
}

// Files reads and removes the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (transfer.LocalFile, error)
	Remove(ctx context.Context, filePath string, baseline *domain.FileStat) error
}

// removal is a file another computer removed, waiting for the guard. revID and version are of the signed removal.
type removal struct {
	record   transfer.FileRecord
	stat     domain.FileStat
	revID    []byte
	version  uint64
	seq      uint64
	isListed bool
}

// Queue is the removals of one pull that wait for the guard.
type Queue struct {
	guard   Guard
	clock   ports.Clock
	vault   domain.VaultID
	link    *vaultlink.Link
	files   Files
	records *transfer.Table
	items   []removal
}

// New returns the empty queue of the pull of the vault.
func New(guard Guard, clock ports.Clock, vault domain.VaultID, link *vaultlink.Link, files Files, table *transfer.Table) *Queue {
	return &Queue{guard: guard, clock: clock, vault: vault, link: link, files: files, records: table, items: nil}
}

// Apply applies the removal of a file: it retires a file this device does not hold, keeps a file changed here and
// queues an unchanged one.
func (q *Queue) Apply(ctx context.Context, stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) error {
	version := stored.Revision.FileVersion
	if !isKnown {
		if version > q.link.GetFloor(stored.Revision.FileID) {
			q.link.AddRetired(vaultlink.CreateRetiredFile(stored.Revision.FileID, version, q.clock.Now()))
		}
		return nil
	}
	local, err := q.files.Read(ctx, record.Path)
	hash, stat, isListed := local.Hash, local.Stat, local.IsListed
	isNotAFile := errors.Is(err, host.ErrNotANote)
	if err != nil && !isNotAFile {
		return err
	}
	switch {
	case hash == "" || isNotAFile:
		q.records.Remove(record.FileID)
		q.link.AddRetired(vaultlink.CreateRetiredFile(record.FileID, version, q.clock.Now()))
	case hash != record.BaseHash:
		record.HeadRev, record.Version = stored.ID, version
		q.records.Set(record)
	default:
		return q.add(removal{record: record, stat: stat, revID: stored.ID, version: version, seq: stored.Seq, isListed: isListed})
	}
	return nil
}

func (q *Queue) add(one removal) error {
	if err := note.CheckRoom(len(q.items)); err != nil {
		return err
	}
	q.Forget(one.record.FileID)
	q.items = append(q.items, one)
	return nil
}

// GetFloor returns the position before the first queued removal, while one waits.
func (q *Queue) GetFloor() (uint64, bool) {
	if len(q.items) == 0 {
		return 0, false
	}
	first := slices.MinFunc(q.items, func(a, b removal) int { return cmp.Compare(a.seq, b.seq) })
	return first.seq - 1, true
}

// Forget drops the queued removal of the file: a later revision of the same pull brought the file back.
func (q *Queue) Forget(fileID []byte) {
	q.items = slices.DeleteFunc(q.items, func(one removal) bool { return bytes.Equal(one.record.FileID, fileID) })
}

// Settle asks the guard and removes the queued files or keeps them. It reports whether it settled any.
func (q *Queue) Settle(ctx context.Context) (bool, error) {
	candidates := make([]transfer.Removal, len(q.items))
	for i, one := range q.items {
		candidates[i] = transfer.Removal{FileID: one.record.FileID, Path: one.record.Path, BaseHash: one.record.BaseHash, RevID: one.revID}
	}
	verdict, err := q.guard.Execute(ctx, transfer.GuardInput{
		Vault: q.vault, Direction: transfer.DirectionApply, Candidates: candidates, Tracked: len(transfer.GetNoteRecords(q.records.List())),
	})
	if err != nil || verdict == transfer.Pause || len(q.items) == 0 {
		return false, err
	}
	for _, one := range q.items {
		if err := q.settleOne(ctx, one, verdict == transfer.Keep); err != nil {
			return false, err
		}
	}
	q.items = nil
	return true, nil
}

func (q *Queue) settleOne(ctx context.Context, one removal, isKept bool) error {
	if !isKept {
		err := q.files.Remove(ctx, one.record.Path, transfer.GetBaseline(one.stat, one.isListed))
		if err == nil || errors.Is(err, host.ErrNotExist) {
			q.records.Remove(one.record.FileID)
			q.link.AddRetired(vaultlink.CreateRetiredFile(one.record.FileID, one.version, q.clock.Now()))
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
	q.records.Set(one.record)
	return nil
}
