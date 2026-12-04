package hoststore

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
)

// Removals is the removals of each vault that wait for an answer, and the answer.
type Removals struct{ state *State }

// NewRemovals returns the paused removals of the vaults kept in the files of state.
func NewRemovals(state *State) *Removals { return &Removals{state: state} }

// ReadPending returns the removals of the vault that wait for an answer, or nil.
func (s *Removals) ReadPending(ctx context.Context, id domain.VaultID) (*transfer.PausedRemovals, error) {
	var state transfer.PausedRemovals
	found, err := s.state.read(ctx, id, pendingFile, &state)
	if err != nil || !found {
		return nil, err
	}
	return &state, nil
}

// WritePending keeps the removals of the vault that wait for an answer.
func (s *Removals) WritePending(ctx context.Context, id domain.VaultID, state transfer.PausedRemovals) error {
	return s.state.write(ctx, id, pendingFile, state)
}

// DeletePending drops the removals of the vault that wait for an answer.
func (s *Removals) DeletePending(ctx context.Context, id domain.VaultID) error {
	return s.state.delete(ctx, id, pendingFile)
}

// ReadApproval returns the answer to the paused removals of the vault, or nil.
func (s *Removals) ReadApproval(ctx context.Context, id domain.VaultID) (*transfer.Approval, error) {
	var approval transfer.Approval
	found, err := s.state.read(ctx, id, answerFile, &approval)
	if err != nil || !found {
		return nil, err
	}
	return &approval, nil
}

// WriteApproval keeps the answer to the paused removals of the vault.
func (s *Removals) WriteApproval(ctx context.Context, id domain.VaultID, approval transfer.Approval) error {
	return s.state.write(ctx, id, answerFile, approval)
}

// DeleteApproval drops the answer to the paused removals of the vault.
func (s *Removals) DeleteApproval(ctx context.Context, id domain.VaultID) error {
	return s.state.delete(ctx, id, answerFile)
}

// HasPending reports whether removals of the vault wait for an answer.
func (s *Removals) HasPending(ctx context.Context, id domain.VaultID) (bool, error) {
	pending, err := s.ReadPending(ctx, id)
	return pending != nil, err
}
