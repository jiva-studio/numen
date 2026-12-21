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
	IsKeyPending  bool      `json:"isKeyPending"`
}

type snapshotRecord struct {
	Hash       string `json:"hash"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"mtime"`
	SourceID   int64  `json:"sourceId"`
	SeenAt     int64  `json:"seenAt,omitempty"`
}

type sightingsDocument struct {
	Notes map[string]snapshotRecord `json:"notes"`
}

type progressRecord struct {
	ShareRootID string `json:"shareRootId"`
	Phase       string `json:"phase"`
}

type sharesDocument struct {
	Shares []progressRecord `json:"shares"`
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
	return ports.Status{LastSyncedAt: document.LastSyncedAt, ConflictCount: document.ConflictCount, IsKeyPending: document.IsKeyPending}, nil
}

// WriteStatus replaces how the last pass over the vault ended.
func (s *Progress) WriteStatus(ctx context.Context, id domain.VaultID, status ports.Status) error {
	return s.state.write(ctx, id, statusFile, statusDocument{LastSyncedAt: status.LastSyncedAt, ConflictCount: status.ConflictCount, IsKeyPending: status.IsKeyPending})
}

// ReadSightings returns the notes of the vault as the last look found them.
func (s *Progress) ReadSightings(ctx context.Context, id domain.VaultID) (map[string]note.FileSnapshot, error) {
	var document sightingsDocument
	if _, err := s.state.read(ctx, id, sightingsFile, &document); err != nil {
		return nil, err
	}
	snapshots := make(map[string]note.FileSnapshot, len(document.Notes))
	for name, record := range document.Notes {
		snapshots[name] = note.FileSnapshot{Hash: record.Hash, Size: record.Size, ModifiedAt: record.ModifiedAt, SourceID: record.SourceID, SeenAt: record.SeenAt}
	}
	return snapshots, nil
}

// WriteSightings replaces the notes of the vault as the last look found them.
func (s *Progress) WriteSightings(ctx context.Context, id domain.VaultID, seen map[string]note.FileSnapshot) error {
	var records map[string]snapshotRecord
	if seen != nil {
		records = make(map[string]snapshotRecord, len(seen))
	}
	for name, snapshot := range seen {
		records[name] = snapshotRecord{Hash: snapshot.Hash, Size: snapshot.Size, ModifiedAt: snapshot.ModifiedAt, SourceID: snapshot.SourceID, SeenAt: snapshot.SeenAt}
	}
	return s.state.write(ctx, id, sightingsFile, sightingsDocument{Notes: records})
}

// ReadShareStates returns where this device stands with the shares it made in the vault.
func (s *Progress) ReadShareStates(ctx context.Context, id domain.VaultID) ([]share.Progress, error) {
	var document sharesDocument
	if _, err := s.state.read(ctx, id, sharesFile, &document); err != nil {
		return nil, err
	}
	if document.Shares == nil {
		return nil, nil
	}
	states := make([]share.Progress, len(document.Shares))
	for i, record := range document.Shares {
		states[i] = share.Progress{ShareRootID: record.ShareRootID, Phase: share.Phase(record.Phase)}
	}
	return states, nil
}

// WriteShareStates replaces where this device stands with the shares it made in the vault.
func (s *Progress) WriteShareStates(ctx context.Context, id domain.VaultID, states []share.Progress) error {
	var records []progressRecord
	if states != nil {
		records = make([]progressRecord, len(states))
	}
	for i, state := range states {
		records[i] = progressRecord{ShareRootID: state.ShareRootID, Phase: string(state.Phase)}
	}
	return s.state.write(ctx, id, sharesFile, sharesDocument{Shares: records})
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
