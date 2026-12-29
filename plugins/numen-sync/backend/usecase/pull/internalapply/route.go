package internalapply

import (
	"context"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// Content brings a note to the head the server sent.
type Content interface {
	Apply(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) error
	IsBodyNeeded(ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool) bool
}

// Removals applies the notes another computer removed, after its guard.
type Removals interface {
	Apply(ctx context.Context, stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) error
	Forget(fileID []byte)
	Settle(ctx context.Context) (bool, error)
	GetFloor() (uint64, bool)
}

// ContentRouter brings the declared files of the service folder to their head, and hands the notes on.
type ContentRouter struct {
	notes    Content
	internal *Applier
}

// RouteContent returns the content of a pull over notes and the declared files.
func (a *Applier) RouteContent(notes Content) *ContentRouter {
	return &ContentRouter{notes: notes, internal: a}
}

// Apply brings the file to the revision.
func (r *ContentRouter) Apply(
	ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool,
) error {
	if transfer.IsInternal(meta.Path) {
		return r.internal.Apply(ctx, stored, meta, record, isKnown)
	}
	return r.notes.Apply(ctx, stored, meta, record, isKnown)
}

// IsBodyNeeded reports whether Apply brings the body of the revision down.
func (r *ContentRouter) IsBodyNeeded(
	ctx context.Context, stored *note.StoredRevision, meta note.Meta, record transfer.FileRecord, isKnown bool,
) bool {
	if transfer.IsInternal(meta.Path) {
		return r.internal.IsBodyNeeded(ctx, meta, record, isKnown)
	}
	return r.notes.IsBodyNeeded(ctx, stored, meta, record, isKnown)
}

// RemovalRouter removes the declared files of the service folder at once, and hands the notes to the guarded queue.
type RemovalRouter struct {
	Removals

	internal *Applier
}

// RouteRemovals returns the removals of a pull over notes and the declared files.
func (a *Applier) RouteRemovals(notes Removals) *RemovalRouter {
	return &RemovalRouter{Removals: notes, internal: a}
}

func (r *RemovalRouter) Apply(ctx context.Context, stored *note.StoredRevision, record transfer.FileRecord, isKnown bool) error {
	if isKnown && transfer.IsInternal(record.Path) {
		return r.internal.remove(ctx, record, stored.Revision.FileVersion)
	}
	return r.Removals.Apply(ctx, stored, record, isKnown)
}

// ForgetAbsent reports whether the record of a file the whole listing of the vault does not hold goes. A declared
// file of the service folder goes with it; the record of a file no entry declares stays.
func (r *RemovalRouter) ForgetAbsent(ctx context.Context, record transfer.FileRecord) (bool, error) {
	if !transfer.IsInternal(record.Path) {
		return true, nil
	}
	return r.internal.forget(ctx, record)
}
