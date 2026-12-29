// Package write brings the head of a file from the server into the vault: over the local file, or through the
// conflict resolver when both computers changed it.
package write

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/healthkey"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// KeyIntegrity is the health item of a file from the server that does not match its revision.
const KeyIntegrity = "integrity-error"

// Resolver settles a file both computers changed.
type Resolver interface {
	Execute(ctx context.Context, in ports.ConflictInput) (ports.ConflictOutcome, error)
}

// Downloads forgets and discards the staged bodies of files.
type Downloads interface {
	Forget(ctx context.Context, vault domain.VaultID, fileID []byte) error
	Discard(ctx context.Context, vault domain.VaultID, fileID []byte) error
}

// Fetcher makes the body of a revision ready to write.
type Fetcher interface {
	Prepare(ctx context.Context, stored *note.StoredRevision, meta note.Meta) (transfer.Body, error)
}

// Adopter makes and keeps the record of a revision.
type Adopter interface {
	Adopt(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) error
	MakeRecord(ctx context.Context, stored *note.StoredRevision, meta note.Meta, previous transfer.FileRecord, isKnown bool) (transfer.FileRecord, error)
	SetRecord(ctx context.Context, record, previous transfer.FileRecord, isKnown bool) error
}

// Files reads the files of the vault.
type Files interface {
	Read(ctx context.Context, filePath string) (transfer.LocalFile, error)
}

// Deps are the services a writer stages, settles, reports and saves files with.
type Deps struct {
	Downloads Downloads
	Conflicts Resolver
	Health    ports.Health
	Clock     ports.Clock
	Records   ports.Records
}

// Parts are the pieces of one pull a writer works on.
type Parts struct {
	Vault    domain.VaultID
	Fetcher  Fetcher
	Adopter  Adopter
	Files    Files
	Table    *transfer.Table
	Progress *restore.Progress
}

// Writer writes the heads of the files of one pull.
type Writer struct {
	deps  Deps
	parts Parts
}

// New returns the writer of one pull.
func New(deps Deps, parts Parts) *Writer {
	return &Writer{deps: deps, parts: parts}
}

// Download writes the head over the local file, which is absent or has not changed since its base. The record keeps the
// path of the head, also when the local file has another one.
func (w *Writer) Download(ctx context.Context, stored *note.StoredRevision, meta note.Meta, local transfer.LocalFile) error {
	rev := stored.Revision
	body, err := w.parts.Fetcher.Prepare(ctx, stored, meta)
	if err != nil {
		return w.settleFailure(ctx, stored, meta, local.Path, err)
	}
	var baseline *domain.FileStat
	if local.Hash != "" {
		baseline = &local.Stat
	}
	previous, isKnown := w.parts.Table.Get(rev.FileID)
	record, err := w.parts.Adopter.MakeRecord(ctx, stored, meta, previous, isKnown)
	if err != nil {
		return err
	}
	if err := body(ctx, local.Path, baseline); err != nil {
		return w.settleWrite(ctx, stored, meta, local.Path, err)
	}
	if err := w.parts.Adopter.SetRecord(ctx, record, previous, isKnown); err != nil {
		return errors.Join(err, w.deps.Downloads.Forget(ctx, w.parts.Vault, rev.FileID))
	}
	w.parts.Progress.AddApplied(local.Path)
	return w.deps.Downloads.Forget(ctx, w.parts.Vault, rev.FileID)
}

// Resolve settles the head against a local file that changed since its base.
func (w *Writer) Resolve(ctx context.Context, stored *note.StoredRevision, meta note.Meta, local transfer.LocalFile) error {
	body, err := w.parts.Fetcher.Prepare(ctx, stored, meta)
	if err != nil {
		return w.settleFailure(ctx, stored, meta, local.Path, err)
	}
	outcome, err := w.deps.Conflicts.Execute(ctx, ports.ConflictInput{
		Vault: w.parts.Vault, Path: local.Path, Local: ports.FileSide{Hash: local.Hash, Stat: local.Stat},
		Head: ports.HeadSide{
			Hash: meta.Hash, Size: meta.Size,
			Replace: func(ctx context.Context, baseline domain.FileStat) error { return body(ctx, local.Path, &baseline) },
		},
		Day: w.deps.Clock.Now(),
	})
	if err != nil {
		return w.holdUnresolved(ctx, stored, meta, local.Path, err)
	}
	previous, isKnown := w.parts.Table.Get(stored.Revision.FileID)
	record, err := w.parts.Adopter.MakeRecord(ctx, stored, meta, previous, isKnown)
	if err != nil {
		return err
	}
	if err := w.parts.Adopter.SetRecord(ctx, record, previous, isKnown); err != nil {
		return errors.Join(err, w.deps.Downloads.Forget(ctx, w.parts.Vault, stored.Revision.FileID))
	}
	if err := w.deps.Records.WriteRecords(ctx, w.parts.Vault, w.parts.Table.List()); err != nil {
		return err
	}
	w.parts.Progress.AddApplied(outcome.Applied...)
	if outcome.Copy != "" {
		w.parts.Progress.AddResolved(local.Path)
	}
	return w.deps.Downloads.Forget(ctx, w.parts.Vault, stored.Revision.FileID)
}

func (w *Writer) settleWrite(ctx context.Context, stored *note.StoredRevision, meta note.Meta, filePath string, err error) error {
	settled := w.settleFailure(ctx, stored, meta, filePath, err)
	if settled != nil && errors.Is(settled, err) && ctx.Err() == nil {
		return transfer.NewWriteError(filePath, err)
	}
	return settled
}

func (w *Writer) settleFailure(ctx context.Context, stored *note.StoredRevision, meta note.Meta, filePath string, err error) error {
	rev := stored.Revision
	switch {
	case errors.Is(err, host.ErrStale), errors.Is(err, host.ErrAlreadyExists):
		return w.settleRace(ctx, stored, meta, filePath)
	case errors.Is(err, host.ErrHashMismatch), errors.Is(err, transfer.ErrIntegrity):
		w.parts.Progress.Hold(stored.Seq)
		return errors.Join(w.deps.Downloads.Discard(ctx, w.parts.Vault, rev.FileID), w.deps.Health.Report(ctx, health.Item{
			Key: KeyIntegrity, Severity: health.Error, Text: "health.fileDamaged", Detail: healthkey.TruncateText(filePath, health.MaxDetailLength), Action: nil,
		}))
	}
	return err
}

func (w *Writer) holdUnresolved(ctx context.Context, stored *note.StoredRevision, meta note.Meta, filePath string, err error) error {
	if errors.Is(err, host.ErrHashMismatch) || errors.Is(err, transfer.ErrIntegrity) {
		return w.settleFailure(ctx, stored, meta, filePath, err)
	}
	w.parts.Progress.AddConflict(filePath, stored.Seq)
	return w.deps.Downloads.Discard(ctx, w.parts.Vault, stored.Revision.FileID)
}

func (w *Writer) settleRace(ctx context.Context, stored *note.StoredRevision, meta note.Meta, filePath string) error {
	if err := w.deps.Downloads.Discard(ctx, w.parts.Vault, stored.Revision.FileID); err != nil {
		return err
	}
	if transfer.IsInternal(filePath) {
		w.parts.Progress.Hold(stored.Seq)
		return nil
	}
	local, err := w.parts.Files.Read(ctx, filePath)
	if err != nil {
		return err
	}
	switch {
	case local.Hash == "":
		w.parts.Progress.AddConflict(filePath, stored.Seq)
		return nil
	case local.Hash == meta.Hash:
		previous, isKnown := w.parts.Table.Get(stored.Revision.FileID)
		return w.parts.Adopter.Adopt(ctx, stored, meta, previous, isKnown)
	}
	return w.Resolve(ctx, stored, meta, local)
}
