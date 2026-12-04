// Package shareapply applies the verified changes of a received share to the files of its vault by the rule of
// three hashes: a file that differs from its base is left as it is and counted as a conflict.
package shareapply

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	domainshare "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/pullstate"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/receive/shareverify"
)

// ErrRateLimited means the server limits the downloads of the share; the pull stops and continues on the next pass.
var ErrRateLimited = errors.New("the server limits the downloads of the share")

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
	verifier *shareverify.Verifier
	state    *pullstate.State
}

// NewApplier returns the applier of the changes of the share over the state of the pull.
func NewApplier(deps Deps, target Target, verifier *shareverify.Verifier, state *pullstate.State) *Applier {
	return &Applier{deps: deps, target: target, verifier: verifier, state: state}
}

// Apply counts a change that does not verify and goes on, refuses a revision older than one the reader has seen
// with an error wrapping domainshare.ErrRolledBack, and otherwise writes, moves or removes the file of the change.
func (a *Applier) Apply(ctx context.Context, change *note.SharedRevision) error {
	if err := a.verifier.Verify(change); err != nil {
		if errors.Is(err, domainshare.ErrRolledBack) {
			return err
		}
		a.state.AddUnverified()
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
		a.state.AddUnverified()
		return nil
	}
	local, stat, err := a.readLocal(ctx, meta.Path)
	if errors.Is(err, host.ErrNotANote) {
		a.state.AddUnsaved(meta.Path, stored.Seq)
		return nil
	}
	if err != nil {
		return err
	}
	record, isKnown := a.state.GetRecord(rev.FileID)
	switch note.Decide(local, record.BaseHash, meta.Hash) {
	case note.Adopt:
		a.state.SetRecord(newPulledRecord(rev.FileID, meta.Path, meta.Hash, stored.ID))
		return a.retire(ctx, record, isKnown, meta.Path, stored.Seq)
	case note.Download:
		return a.download(ctx, stored, meta, stat, local == "")
	case note.Conflict:
	}
	a.state.AddConflict(meta.Path, stored.Seq)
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
		a.state.AddConflict(previous.Path, seq)
		return nil
	}
	return a.moveToTrash(ctx, previous.Path)
}

func (a *Applier) remove(ctx context.Context, fileID []byte, seq uint64) error {
	record, isKnown := a.state.GetRecord(fileID)
	if !isKnown {
		return nil
	}
	local, _, err := a.readLocal(ctx, record.Path)
	if errors.Is(err, host.ErrNotANote) {
		a.state.RemoveRecord(fileID)
		return nil
	}
	if err != nil {
		return err
	}
	if local != "" && local != record.BaseHash {
		a.state.AddConflict(record.Path, seq)
		return nil
	}
	if local != "" {
		if err := a.moveToTrash(ctx, record.Path); err != nil {
			return err
		}
	}
	a.state.RemoveRecord(fileID)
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

func newPulledRecord(fileID []byte, path, baseHash string, headRev []byte) transfer.FileRecord {
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.BaseHash, record.HeadRev = fileID, path, baseHash, headRev
	return record
}
