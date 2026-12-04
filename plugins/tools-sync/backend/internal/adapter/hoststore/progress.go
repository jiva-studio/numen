package hoststore

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/note"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Progress is how the last pass over each vault ended, the notes it saw, the files it missed and where this device
// stands with the shares it made in the vault.
type Progress struct{ state *State }

// NewProgress returns the progress of the vaults kept in the files of state.
func NewProgress(state *State) *Progress { return &Progress{state: state} }

type statusDocument struct {
	LastSyncedAt  time.Time `json:"lastSyncedAt"`
	ConflictCount int       `json:"conflictCount"`
}

type sightingsDocument struct {
	Notes map[string]note.FileSnapshot `json:"notes"`
}

type sharesDocument struct {
	Shares []share.Progress `json:"shares"`
}

type absencesDocument struct {
	Absent map[string]int64 `json:"absent"`
}

// ReadStatus returns how the last pass over the vault ended.
func (s *Progress) ReadStatus(ctx context.Context, id domain.VaultID) (ports.Status, error) {
	var document statusDocument
	if _, err := s.state.read(ctx, id, statusFile, &document); err != nil {
		return ports.Status{}, err
	}
	return ports.Status{LastSyncedAt: document.LastSyncedAt, ConflictCount: document.ConflictCount}, nil
}

// WriteStatus replaces how the last pass over the vault ended.
func (s *Progress) WriteStatus(ctx context.Context, id domain.VaultID, status ports.Status) error {
	return s.state.write(ctx, id, statusFile, statusDocument{LastSyncedAt: status.LastSyncedAt, ConflictCount: status.ConflictCount})
}

// ReadSightings returns the notes of the vault as the last look found them.
func (s *Progress) ReadSightings(ctx context.Context, id domain.VaultID) (map[string]note.FileSnapshot, error) {
	var document sightingsDocument
	if _, err := s.state.read(ctx, id, sightingsFile, &document); err != nil {
		return nil, err
	}
	if document.Notes == nil {
		return map[string]note.FileSnapshot{}, nil
	}
	return document.Notes, nil
}

// WriteSightings replaces the notes of the vault as the last look found them.
func (s *Progress) WriteSightings(ctx context.Context, id domain.VaultID, seen map[string]note.FileSnapshot) error {
	return s.state.write(ctx, id, sightingsFile, sightingsDocument{Notes: seen})
}

// ReadShareStates returns where this device stands with the shares it made in the vault.
func (s *Progress) ReadShareStates(ctx context.Context, id domain.VaultID) ([]share.Progress, error) {
	var document sharesDocument
	_, err := s.state.read(ctx, id, sharesFile, &document)
	return document.Shares, err
}

// WriteShareStates replaces where this device stands with the shares it made in the vault.
func (s *Progress) WriteShareStates(ctx context.Context, id domain.VaultID, states []share.Progress) error {
	return s.state.write(ctx, id, sharesFile, sharesDocument{Shares: states})
}

// ReadAbsences returns when each synced file that is gone from the vault was first missed.
func (s *Progress) ReadAbsences(ctx context.Context, id domain.VaultID) (map[string]int64, error) {
	var document absencesDocument
	if _, err := s.state.read(ctx, id, absencesFile, &document); err != nil {
		return nil, err
	}
	if document.Absent == nil {
		return map[string]int64{}, nil
	}
	return document.Absent, nil
}

// WriteAbsences replaces when each synced file that is gone from the vault was first missed.
func (s *Progress) WriteAbsences(ctx context.Context, id domain.VaultID, absent map[string]int64) error {
	return s.state.write(ctx, id, absencesFile, absencesDocument{Absent: absent})
}
