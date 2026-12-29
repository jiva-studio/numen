// Package internalapply applies the revisions of the declared files of the service folder: a removal wins over a
// change, of two changes the later one wins, and no copy of either is made.
package internalapply

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Files reads and removes the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (transfer.LocalFile, error)
	Remove(ctx context.Context, filePath string, baseline *domain.FileStat) error
}

// Writer writes the head of a file over the local file.
type Writer interface {
	Download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, local transfer.LocalFile) error
}

// Adopter keeps the record of a revision.
type Adopter interface {
	Adopt(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) error
}

// Parts are the pieces of one pull the declared files are applied with.
type Parts struct {
	Declared transfer.MaskSet
	Files    Files
	Writer   Writer
	Adopter  Adopter
	Table    *transfer.Table
	Link     *vaultlink.Link
	Clock    ports.Clock
	Progress *restore.Progress
}

// Applier applies the declared files of one pull.
type Applier struct {
	parts Parts
}

// New returns the applier of the declared files of one pull.
func New(parts Parts) *Applier { return &Applier{parts: parts} }

// Apply brings a declared file to the revision. A revision of a file no entry declares is passed over, and its
// record stays.
func (a *Applier) Apply(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) error {
	if !a.parts.Declared.IsDeclared(meta.Path) {
		return nil
	}
	local, err := a.parts.Files.Read(ctx, meta.Path)
	if err != nil {
		return err
	}
	if isLocalKept(local, meta, record, isKnown) {
		return a.parts.Adopter.Adopt(ctx, stored, meta, record, isKnown)
	}
	return a.parts.Writer.Download(ctx, stored, meta, local)
}

// IsBodyNeeded reports whether Apply brings the body of the revision down.
func (a *Applier) IsBodyNeeded(ctx context.Context, meta note.Meta, record transfer.FileRecord, isKnown bool) bool {
	if !a.parts.Declared.IsDeclared(meta.Path) {
		return false
	}
	local, err := a.parts.Files.Read(ctx, meta.Path)
	return err == nil && !isLocalKept(local, meta, record, isKnown)
}

func (a *Applier) forget(ctx context.Context, record transfer.FileRecord) (bool, error) {
	if !a.parts.Declared.IsDeclared(record.Path) {
		return false, nil
	}
	return true, a.removeFile(ctx, record.Path)
}

func isLocalKept(local transfer.LocalFile, meta note.Meta, record transfer.FileRecord, isKnown bool) bool {
	switch {
	case local.Hash == meta.Hash:
		return true
	case local.Hash == "":
		return isKnown && record.Path == meta.Path
	case isKnown && local.Hash == record.BaseHash:
		return false
	}
	return local.Stat.ModTime.After(time.Unix(0, meta.MTime))
}

func (a *Applier) remove(ctx context.Context, record transfer.FileRecord, version uint64) error {
	if !a.parts.Declared.IsDeclared(record.Path) {
		return nil
	}
	if err := a.removeFile(ctx, record.Path); err != nil {
		return err
	}
	a.parts.Table.Remove(record.FileID)
	a.parts.Link.AddRetired(vaultlink.CreateRetiredFile(record.FileID, version, a.parts.Clock.Now()))
	a.parts.Progress.AddApplied(record.Path)
	return nil
}

func (a *Applier) removeFile(ctx context.Context, filePath string) error {
	err := a.parts.Files.Remove(ctx, filePath, nil)
	if errors.Is(err, host.ErrNotExist) {
		return nil
	}
	return err
}
