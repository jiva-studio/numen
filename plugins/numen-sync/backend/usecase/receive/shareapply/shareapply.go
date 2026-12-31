// Package shareapply applies the verified changes of a received share to the files of its vault by the rule of
// three hashes: a file that differs from its base is left as it is and counted as a conflict.
package shareapply

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/restore"
	domainshare "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// Verifier verifies the changes of the share and opens the metadata of a revision.
type Verifier interface {
	Verify(change *note.SharedRevision) error
	OpenMeta(rev *note.Revision) (note.Meta, bool)
}

// Deps are what applying the changes needs.
type Deps struct {
	Files   ports.Files
	Notes   ports.NoteHost
	Blobs   ports.ShareReader
	Opener  ports.BlobOpener
	Records ports.Records
}

// Target is the received share the changes are applied to: its vault, its id and the record of the share in the
// link, which keeps the revisions the reader has seen.
type Target struct {
	VaultID     domain.VaultID
	ShareRootID []byte
	Received    *vaultlink.ShareRecord
}

// Applier applies the changes of one pull.
type Applier struct {
	deps     Deps
	target   Target
	verifier Verifier
	records  *transfer.Table
	progress *restore.Progress
	listed   map[string]bool
}

// NewApplier returns the applier of the changes of the share over the records of the vault and the result of the
// pull.
func NewApplier(deps Deps, target Target, verifier Verifier, records *transfer.Table, progress *restore.Progress) *Applier {
	return &Applier{deps: deps, target: target, verifier: verifier, records: records, progress: progress, listed: map[string]bool{}}
}

// Apply counts a change that does not verify and goes on, refuses a revision older than one the reader has seen
// with an error wrapping domainshare.ErrRolledBack, and otherwise writes, moves or removes the file of the change. A
// blob the server may not serve now holds the change and returns the domainshare.RateLimitedError of the server.
func (a *Applier) Apply(ctx context.Context, change *note.SharedRevision) error {
	if err := a.verifier.Verify(change); err != nil {
		if errors.Is(err, domainshare.ErrRolledBack) {
			return err
		}
		a.progress.AddUnverified()
		return nil
	}
	stored := change.Stored
	rev := stored.Revision
	if a.target.Received.IsRegressed(rev.FileID, stored.ID, rev.FileVersion) {
		return fmt.Errorf("%w: a file is served at a revision older than the one this reader has seen", domainshare.ErrRolledBack)
	}
	a.target.Received.RecordRevision(rev.FileID, stored.ID, rev.FileVersion)
	if change.HasLeft || rev.IsDeleted {
		return a.remove(ctx, rev.FileID, stored.Seq)
	}
	return a.place(ctx, stored)
}

func (a *Applier) place(ctx context.Context, stored *note.StoredRevision) error {
	rev := stored.Revision
	meta, isOpened := a.verifier.OpenMeta(rev)
	if !isOpened {
		a.progress.AddUnverified()
		return nil
	}
	a.listed[meta.Path] = true
	local, stat, err := a.readLocal(ctx, meta.Path)
	if errors.Is(err, host.ErrNotANote) {
		a.progress.AddUnsaved(meta.Path, stored.Seq)
		return nil
	}
	if err != nil {
		return err
	}
	record, isKnown := a.records.Get(rev.FileID)
	switch note.Decide(local, record.BaseHash, meta.Hash) {
	case note.Adopt:
		a.records.Set(newPulledRecord(stored, meta))
		return a.retire(ctx, record, isKnown, meta.Path, stored.Seq)
	case note.Download:
		return a.download(ctx, stored, meta, stat, local == "")
	case note.Conflict:
	}
	a.progress.AddConflict(meta.Path, stored.Seq)
	return nil
}

func (a *Applier) retire(ctx context.Context, previous transfer.FileRecord, isKnown bool, path string, seq uint64) error {
	if !isKnown || previous.Path == path {
		return nil
	}
	local, _, err := a.readLocal(ctx, previous.Path)
	if errors.Is(err, host.ErrNotANote) {
		return nil
	}
	if err != nil || local == "" {
		return err
	}
	if local != previous.BaseHash {
		a.progress.AddConflict(previous.Path, seq)
		return nil
	}
	return a.moveToTrash(ctx, previous.Path)
}

func (a *Applier) remove(ctx context.Context, fileID []byte, seq uint64) error {
	record, isKnown := a.records.Get(fileID)
	if !isKnown {
		return nil
	}
	local, _, err := a.readLocal(ctx, record.Path)
	if errors.Is(err, host.ErrNotANote) {
		a.records.Remove(fileID)
		return nil
	}
	if err != nil {
		return err
	}
	if local != "" && local != record.BaseHash {
		a.progress.AddConflict(record.Path, seq)
		return nil
	}
	if local != "" {
		if err := a.moveToTrash(ctx, record.Path); err != nil {
			return err
		}
	}
	a.records.Remove(fileID)
	return nil
}

// RemoveAbsent removes each file whose id a full listing of the share did not name: a file that matches its base goes
// to the trash, an edited one stays and is reported as a conflict. Either way its record is dropped. A path that a
// file of the listing names is left as it is, whether or not that file has a record. A file that fails keeps its
// record for the next reset, and the others are still removed.
func (a *Applier) RemoveAbsent(ctx context.Context, present map[string]bool) error {
	records := slices.Clone(a.records.List())
	held := maps.Clone(a.listed)
	for _, record := range records {
		if present[string(record.FileID)] {
			held[record.Path] = true
		}
	}
	var failures []error
	for _, record := range records {
		if present[string(record.FileID)] {
			continue
		}
		if held[record.Path] {
			a.records.Remove(record.FileID)
			continue
		}
		failures = append(failures, a.removeAbsent(ctx, record))
	}
	return errors.Join(failures...)
}

func (a *Applier) removeAbsent(ctx context.Context, record transfer.FileRecord) error {
	local, _, err := a.readLocal(ctx, record.Path)
	if errors.Is(err, host.ErrNotANote) {
		a.records.Remove(record.FileID)
		return nil
	}
	if err != nil {
		return err
	}
	switch {
	case local == "":
	case local != record.BaseHash:
		a.progress.ReportConflict(record.Path)
	default:
		if err := a.moveToTrash(ctx, record.Path); err != nil {
			return err
		}
	}
	a.records.Remove(record.FileID)
	return nil
}

func (a *Applier) moveToTrash(ctx context.Context, path string) error {
	removals, err := a.deps.Notes.GetNotes(a.target.VaultID).RemoveNotes(ctx, []string{path})
	if err != nil {
		return err
	}
	for _, removal := range removals {
		if removal.Err != nil && !errors.Is(removal.Err, host.ErrNotExist) {
			return removal.Err
		}
	}
	return nil
}

func (a *Applier) readLocal(ctx context.Context, path string) (string, domain.FileStat, error) {
	content, stat, err := a.deps.Files.Read(ctx, path)
	if errors.Is(err, host.ErrNotExist) {
		return "", domain.FileStat{}, nil
	}
	if err != nil {
		return "", domain.FileStat{}, err
	}
	return note.Hash(content), stat, nil
}

func newPulledRecord(stored *note.StoredRevision, meta note.Meta) transfer.FileRecord {
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.BaseHash, record.HeadRev = stored.Revision.FileID, meta.Path, meta.Hash, stored.ID
	record.Size, record.ModifiedAt = meta.Size, meta.MTime
	return record
}
