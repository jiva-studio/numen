// Package apply applies a page of revisions from the server to the vault, one file at a time.
package apply

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/restore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Verifier opens the metadata of a revision and checks its signature and its path.
type Verifier interface {
	Check(stored *note.StoredRevision) (note.Meta, error)
}

// Detector tells the revisions a pull must not apply.
type Detector interface {
	IsKnownHead(stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) bool
	IsRegressed(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool
	IsJump(rev *note.Revision, record transfer.FileRecord, isKnown bool) bool
}

// Folders moves the folders a page moves whole.
type Folders interface {
	Apply(ctx context.Context, page []*note.StoredRevision) error
}

// Content brings a file to the head the server sent.
type Content interface {
	Apply(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) error
}

// Removals applies the files another computer removed. Forget drops a removal that waits when a later revision of the
// same pull brings its file back.
type Removals interface {
	Apply(ctx context.Context, stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) error
	Forget(fileID []byte)
}

// Report keeps the files a pull did not apply, by reason.
type Report interface {
	AddRollback(name string) error
	AddJump(name string) error
	CheckUnsavedRoom() error
	AddUnsaved(path string)
	AddFailure(err error) error
}

// Parts are the pieces of one pull a page is applied with.
type Parts struct {
	Verifier Verifier
	Detector Detector
	Folders  Folders
	Content  Content
	Removals Removals
	Records  *transfer.Table
	Report   Report
	Progress *restore.Progress
	Retries  Waits
	Clock    ports.Clock
	Vault    domain.VaultID
}

// Applier applies the pages of one pull.
type Applier struct {
	parts Parts
}

// New returns the applier of the pages of one pull.
func New(parts Parts) *Applier {
	return &Applier{parts: parts}
}

// ApplyPage applies the folder moves of the page and then each revision. A file the host refused or whose blob is
// missing is held for the next pull; any other failure stops the page.
func (a *Applier) ApplyPage(ctx context.Context, page []*note.StoredRevision) error {
	if err := a.parts.Folders.Apply(ctx, page); err != nil {
		return err
	}
	for _, stored := range page {
		err := a.apply(ctx, stored)
		if err == nil {
			continue
		}
		if refusal, isRefused := transfer.GetWriteError(ctx, err); isRefused {
			if err := a.parts.Report.CheckUnsavedRoom(); err != nil {
				return err
			}
			a.skipFile(stored, refusal)
			continue
		}
		if !note.IsBlobFailure(err) {
			return err
		}
		if err := a.parts.Report.AddFailure(err); err != nil {
			return err
		}
		a.parts.Progress.Hold(stored.Seq)
	}
	return nil
}

func (a *Applier) apply(ctx context.Context, stored *note.StoredRevision) error {
	meta, isVerified := a.verify(stored)
	if !isVerified {
		return nil
	}
	rev := stored.Revision
	record, isKnown := a.parts.Records.Get(rev.FileID)
	if a.parts.Detector.IsKnownHead(stored, record, isKnown) {
		return nil
	}
	if a.parts.Detector.IsJump(rev, record, isKnown) {
		return a.skipJump(stored, meta)
	}
	if (isKnown || !rev.IsDeleted) && a.parts.Detector.IsRegressed(rev, record, isKnown) {
		return a.parts.Report.AddRollback(getName(rev, meta))
	}
	if rev.IsDeleted {
		return a.parts.Removals.Apply(ctx, stored, record, isKnown)
	}
	a.parts.Removals.Forget(rev.FileID)
	if a.isWaiting(stored) {
		a.keepUnsaved(stored, meta.Path)
		return nil
	}
	if err := a.parts.Content.Apply(ctx, stored, meta, record, isKnown); err != nil {
		if note.IsBlobFailure(err) {
			return fmt.Errorf("download %s: %w", meta.Path, err)
		}
		return err
	}
	a.parts.Retries.Forget(a.parts.Vault, rev.FileID)
	return nil
}

func (a *Applier) verify(stored *note.StoredRevision) (note.Meta, bool) {
	meta, err := a.parts.Verifier.Check(stored)
	if errors.Is(err, note.ErrUnknownShare) || errors.Is(err, note.ErrUnknownEpoch) {
		a.parts.Progress.Hold(stored.Seq)
	}
	if err != nil {
		a.parts.Progress.AddUnverified()
		return note.Meta{}, false
	}
	return meta, true
}

func (a *Applier) skipJump(stored *note.StoredRevision, meta note.Meta) error {
	if err := a.parts.Report.AddJump(getName(stored.Revision, meta)); err != nil {
		return err
	}
	a.parts.Progress.Hold(stored.Seq)
	return nil
}

func (a *Applier) skipFile(stored *note.StoredRevision, refusal *transfer.WriteError) {
	a.parts.Retries.Fail(a.parts.Vault, stored.Revision.FileID, stored.ID, a.parts.Clock.Now())
	a.keepUnsaved(stored, refusal.GetPath())
}

func (a *Applier) keepUnsaved(stored *note.StoredRevision, path string) {
	a.parts.Progress.Hold(stored.Seq)
	a.parts.Report.AddUnsaved(path)
}

func (a *Applier) isWaiting(stored *note.StoredRevision) bool {
	return a.parts.Retries.IsWaiting(a.parts.Vault, stored.Revision.FileID, stored.ID, a.parts.Clock.Now())
}

func getName(rev *note.Revision, meta note.Meta) string {
	if rev.IsDeleted {
		return fmt.Sprintf("%x", rev.FileID)
	}
	return meta.Path
}
