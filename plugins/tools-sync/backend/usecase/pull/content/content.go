// Package content applies the head of a file the server sent: it adopts the head the vault already holds, moves a
// renamed file, lists a heavy file, downloads the head or settles a conflict.
package content

import (
	"bytes"
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Files reads, moves and removes the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (transfer.LocalFile, error)
	Move(ctx context.Context, from, to string, baseline *domain.FileStat) error
	Remove(ctx context.Context, filePath string, baseline *domain.FileStat) error
}

// AbsentFiles keeps the files of the vault that are listed without their content.
type AbsentFiles interface {
	IsLazy(meta note.Meta, isListed bool) bool
	Evict(ctx context.Context, filePath, hash string) error
	List(ctx context.Context, meta note.Meta) error
	DropListed(ctx context.Context, filePath string) error
}

// Adopter makes and keeps the record of a revision.
type Adopter interface {
	Adopt(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) error
	MakeRecord(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) (transfer.FileRecord, error)
	SetRecord(ctx context.Context, record, previous transfer.FileRecord, isKnown bool) error
}

// Writer writes the head of a file over the local file, or settles it against a local change.
type Writer interface {
	Download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, stat domain.FileStat, isAbsent bool) error
	Resolve(ctx context.Context, stored *note.StoredRevision, meta note.Meta, hash string, stat domain.FileStat) error
}

// Parts are the pieces of one pull the heads are applied with.
type Parts struct {
	Files       Files
	AbsentFiles AbsentFiles
	Adopter     Adopter
	Writer      Writer
	Table       *transfer.Table
	Progress    *restore.Progress
}

// Applier applies the heads of the files of one pull.
type Applier struct {
	parts Parts
}

// New returns the applier of the heads of one pull.
func New(parts Parts) *Applier {
	return &Applier{parts: parts}
}

// Apply brings the file to the revision, by the state of the local file against the record. A file removed here
// whose revision changes only its metadata, such as the revision that wraps it into a share, is not downloaded again:
// the record moves to the revision and the next push sends the removal.
func (a *Applier) Apply(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) error {
	local, err := a.parts.Files.Read(ctx, meta.Path)
	hash, stat, isListed := local.Hash, local.Stat, local.IsListed
	if err != nil {
		return refuseNotANote(meta.Path, err)
	}
	if isKnown && record.Path != meta.Path && transfer.IsMetadataOnly(record, stored.Revision.BlobID, meta.Hash) {
		isHandled, err := a.applyMove(ctx, stored, meta, record, hash, stat)
		if isHandled || err != nil {
			return err
		}
	}
	if isRemovedHere(hash, stored, meta, record, isKnown) {
		return a.parts.Adopter.Adopt(ctx, stored, meta, record, isKnown)
	}
	switch note.Decide(hash, getBase(stored, meta, record, isKnown), meta.Hash) {
	case note.Adopt:
		return a.parts.Adopter.Adopt(ctx, stored, meta, record, isKnown)
	case note.Download:
		if a.parts.AbsentFiles.IsLazy(meta, isListed) {
			return a.list(ctx, listEntry{stored: stored, meta: meta, previous: record, local: hash, isListed: isListed, isKnown: isKnown})
		}
		return a.parts.Writer.Download(ctx, stored, meta, stat, hash == "")
	case note.Conflict:
	}
	return a.parts.Writer.Resolve(ctx, stored, meta, hash, stat)
}

func getBase(stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) string {
	if isKnown && record.SentHash != "" && record.SentHash == meta.Hash && bytes.Equal(stored.Revision.ParentID, record.HeadRev) {
		return meta.Hash
	}
	return record.BaseHash
}

// IsBodyNeeded reports whether Apply brings the body of the revision down, by the same state of the local file, so a pull
// can fetch it ahead. It changes nothing; a file it cannot read is left to Apply.
func (a *Applier) IsBodyNeeded(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) bool {
	local, err := a.parts.Files.Read(ctx, meta.Path)
	if err != nil || isKnown && transfer.IsMetadataOnly(record, stored.Revision.BlobID, meta.Hash) {
		return false
	}
	switch note.Decide(local.Hash, getBase(stored, meta, record, isKnown), meta.Hash) {
	case note.Adopt:
		return false
	case note.Download:
		return !a.parts.AbsentFiles.IsLazy(meta, local.IsListed)
	case note.Conflict:
	}
	return true
}

func isRemovedHere(hash string, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) bool {
	return hash == "" && isKnown && record.Path == meta.Path && transfer.IsMetadataOnly(record, stored.Revision.BlobID, meta.Hash)
}

func (a *Applier) applyMove(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, localAtNew string, newStat domain.FileStat) (bool, error) {
	if localAtNew == meta.Hash {
		return true, a.parts.Adopter.Adopt(ctx, stored, meta, record, true)
	}
	local, err := a.parts.Files.Read(ctx, record.Path)
	oldHash, oldStat, isListed := local.Hash, local.Stat, local.IsListed
	if errors.Is(err, host.ErrNotANote) {
		return false, nil
	}
	if err != nil || oldHash == "" {
		return false, err
	}
	if localAtNew != "" {
		return true, a.resolveTaken(ctx, stored, meta, localAtNew, newStat, moveSource{record: record, stat: oldStat})
	}
	if err := a.parts.Files.Move(ctx, record.Path, meta.Path, transfer.GetBaseline(oldStat, isListed)); err != nil {
		if errors.Is(err, host.ErrStale) || errors.Is(err, host.ErrAlreadyExists) {
			a.parts.Progress.AddConflict(meta.Path, stored.Seq)
			return true, nil
		}
		return true, err
	}
	a.parts.Progress.AddApplied(meta.Path)
	return true, a.parts.Adopter.Adopt(ctx, stored, meta, record, true)
}

type moveSource struct {
	record transfer.FileRecord
	stat   domain.FileStat
}

func (a *Applier) resolveTaken(ctx context.Context, stored *note.StoredRevision, meta note.Meta, hash string, stat domain.FileStat, from moveSource) error {
	if err := a.parts.Writer.Resolve(ctx, stored, meta, hash, stat); err != nil {
		return err
	}
	if moved, isKnown := a.parts.Table.Get(from.record.FileID); !isKnown || moved.Path != meta.Path || from.stat.Hash != from.record.BaseHash {
		return nil
	}
	err := a.parts.Files.Remove(ctx, from.record.Path, &from.stat)
	if errors.Is(err, host.ErrNotExist) || errors.Is(err, host.ErrStale) {
		return nil
	}
	return err
}

type listEntry struct {
	stored   *note.StoredRevision
	meta     note.Meta
	previous transfer.FileRecord
	local    string
	isListed bool
	isKnown  bool
}

func (a *Applier) list(ctx context.Context, item listEntry) error {
	stored, meta, previous := item.stored, item.meta, item.previous
	if item.local != "" && !item.isListed {
		if err := a.parts.AbsentFiles.Evict(ctx, meta.Path, item.local); err != nil {
			return a.holdOnRefusal(err, host.ErrChanged, meta.Path, stored.Seq)
		}
	}
	if err := a.parts.AbsentFiles.List(ctx, meta); err != nil {
		return a.holdOnRefusal(err, host.ErrFilePresent, meta.Path, stored.Seq)
	}
	if item.isKnown && previous.Path != meta.Path {
		if err := a.parts.AbsentFiles.DropListed(ctx, previous.Path); err != nil {
			return err
		}
	}
	record, err := a.parts.Adopter.MakeRecord(ctx, stored, meta, previous, item.isKnown)
	if err != nil {
		return err
	}
	if err := a.parts.Adopter.SetRecord(ctx, record, previous, item.isKnown); err != nil {
		return err
	}
	a.parts.Progress.AddApplied(meta.Path)
	return nil
}

func (a *Applier) holdOnRefusal(err, refusal error, filePath string, seq uint64) error {
	if errors.Is(err, refusal) {
		a.parts.Progress.AddConflict(filePath, seq)
		return nil
	}
	return err
}

func refuseNotANote(filePath string, err error) error {
	if errors.Is(err, host.ErrNotANote) {
		return transfer.NewWriteError(filePath, err)
	}
	return err
}
