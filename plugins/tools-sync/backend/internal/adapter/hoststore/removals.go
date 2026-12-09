package hoststore

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Removals is the removals of each vault that wait for an answer, with the answer once it is given.
type Removals struct{ state *State }

// NewRemovals returns the paused removals of the vaults kept in the files of state.
func NewRemovals(state *State) *Removals { return &Removals{state: state} }

// ReadPending returns the removals of the vault that wait for an answer, or nil.
func (s *Removals) ReadPending(ctx context.Context, id domain.VaultID) (*transfer.PausedRemovals, error) {
	var record pausedRecord
	found, err := s.state.read(ctx, id, pendingFile, &record)
	if err != nil || !found {
		return nil, err
	}
	state := fromPausedRecord(record)
	return &state, nil
}

// WritePending keeps the removals of the vault that wait for an answer.
func (s *Removals) WritePending(ctx context.Context, id domain.VaultID, state transfer.PausedRemovals) error {
	return s.state.write(ctx, id, pendingFile, toPausedRecord(state))
}

// DeletePending drops the removals of the vault that wait for an answer.
func (s *Removals) DeletePending(ctx context.Context, id domain.VaultID) error {
	return s.state.delete(ctx, id, pendingFile)
}

// HasPending reports whether removals of the vault wait for an answer. An answered pause does not wait.
func (s *Removals) HasPending(ctx context.Context, id domain.VaultID) (bool, error) {
	pending, err := s.ReadPending(ctx, id)
	return pending != nil && pending.Answer == nil, err
}
