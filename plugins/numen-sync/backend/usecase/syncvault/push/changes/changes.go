// Package changes reads what changed on this device in a synced vault since its last pass.
package changes

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// State is the link and the records of a vault.
type State interface {
	ports.Links
	ports.Records
}

// Scanner lists the notes that changed on this device and the sightings it read and wrote.
type Scanner interface {
	Execute(ctx context.Context, in transfer.ScanInput) ([]transfer.Change, map[string]note.FileSnapshot, error)
}

// Detector finds the files that moved and the ones that are gone from the sightings of the scan.
type Detector interface {
	Execute(ctx context.Context, in transfer.ScanInput, seen map[string]note.FileSnapshot) (transfer.Scan, error)
}

// InternalFinder finds what changed in the declared files of the service folder.
type InternalFinder interface {
	Execute(ctx context.Context, id domain.VaultID, records []transfer.FileRecord) (transfer.InternalChanges, error)
}

// Deps are where the changes are read from.
type Deps struct {
	State    State
	Scan     Scanner
	Detect   Detector
	Internal InternalFinder
}

// ReadChanges reads what changed on this device in a synced vault.
type ReadChanges struct {
	deps Deps
}

// NewReadChanges returns the use case over the dependencies.
func NewReadChanges(deps Deps) *ReadChanges {
	return &ReadChanges{deps: deps}
}

// HasWork reports whether the vault holds a change, a move or a removal old enough to send, without the server.
func (u *ReadChanges) HasWork(ctx context.Context, id domain.VaultID) (bool, error) {
	found, err := u.Execute(ctx, id, transfer.ScanMode{IsSettlingListed: false, IsUnreadableRefused: false})
	if err != nil {
		return false, err
	}
	isInternal := len(found.Internal.Changes)+len(found.Internal.Removals) > 0
	return isInternal || len(found.Changes)+len(found.Scan.Moves)+len(found.Scan.Removals) > 0, nil
}

// Execute reads the changes of the vault, listed as mode says.
func (u *ReadChanges) Execute(ctx context.Context, id domain.VaultID, mode transfer.ScanMode) (ports.LocalChanges, error) {
	var found ports.LocalChanges
	records, err := u.deps.State.ReadRecords(ctx, id)
	if err != nil {
		return found, err
	}
	notes := transfer.GetNoteRecords(records)
	input := transfer.ScanInput{VaultID: id, Bases: transfer.GetBases(notes), Records: notes, ScanMode: mode}
	changes, seen, err := u.deps.Scan.Execute(ctx, input)
	if err != nil {
		return found, err
	}
	scan, err := u.deps.Detect.Execute(ctx, input, seen)
	if err != nil {
		return found, err
	}
	link, err := u.deps.State.ReadLink(ctx, id)
	if err != nil {
		return found, err
	}
	// A failure of the declared files leaves the notes to send.
	internal, internalErr := u.deps.Internal.Execute(ctx, id, transfer.GetInternalRecords(records))
	if internalErr != nil && ctx.Err() != nil {
		return found, internalErr
	}
	return ports.LocalChanges{
		Records: records, Changes: changes, Scan: scan, Internal: internal, InternalErr: internalErr, Failures: link.UploadFailures,
	}, nil
}
