// Package resend sends the files of a vault a recovery found lost on the server, and the removals of the files it
// found removed on this device, and keeps the records of the recovery in step with what the server committed.
package resend

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/restore/recoverystate"
)

// Committer commits notes to the server.
type Committer interface {
	Execute(ctx context.Context, in ports.CommitInput) ([]ports.CommitOutcome, error)
}

// Remover commits the removal of notes to the server.
type Remover interface {
	Execute(ctx context.Context, in transfer.RemoveInput) ([]ports.CommitOutcome, error)
}

// Deps are what sending needs.
type Deps struct {
	Commit  Committer
	Remove  Remover
	Records ports.Records
	Clock   ports.Clock
}

// Target is the vault the files are sent to: its local id, the synced vault with its keys, and its shares.
type Target struct {
	VaultID domain.VaultID
	Vault   transfer.Vault
	Shares  []share.Root
}

// Sender sends the files of one recovery.
type Sender struct {
	deps  Deps
	target Target
	state *recoverystate.State
}

// NewSender returns the sender to the vault over the state of the recovery.
func NewSender(deps Deps, target Target, state *recoverystate.State) *Sender {
	return &Sender{deps: deps, target: target, state: state}
}

// Send commits the files. When the server refuses a batch that holds a file recreated on top of no revision, it
// commits the files one by one, and a recreated file the server refuses again as a new file.
func (s *Sender) Send(ctx context.Context, files []transfer.File) error {
	if len(files) == 0 {
		return nil
	}
	_, err := s.commit(ctx, files)
	if errors.Is(err, transfer.ErrInvalidRevision) && slices.ContainsFunc(files, isRecreated) {
		return s.sendApart(ctx, files)
	}
	return err
}

func (s *Sender) sendApart(ctx context.Context, files []transfer.File) error {
	for _, file := range files {
		_, err := s.commit(ctx, []transfer.File{file})
		if errors.Is(err, transfer.ErrInvalidRevision) && isRecreated(file) {
			err = s.sendAsNew(ctx, file)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Sender) sendAsNew(ctx context.Context, file transfer.File) error {
	old := file.FileID
	file.FileID = nil
	outcomes, err := s.commit(ctx, []transfer.File{file})
	if err != nil || len(outcomes) != 1 || outcomes[0].Status != transfer.Committed {
		return err
	}
	s.state.DeleteRecord(old)
	return s.deps.Records.WriteRecords(ctx, s.target.VaultID, s.state.ListRecords())
}

func (s *Sender) commit(ctx context.Context, files []transfer.File) ([]ports.CommitOutcome, error) {
	outcomes, err := s.deps.Commit.Execute(ctx, ports.CommitInput{VaultID: s.target.VaultID, Vault: s.target.Vault, Files: files, Shares: s.target.Shares})
	if err != nil {
		return nil, err
	}
	for _, outcome := range outcomes {
		if outcome.Status == transfer.Committed {
			s.state.SetRecord(outcome.Record)
		}
	}
	return outcomes, nil
}

func isRecreated(file transfer.File) bool {
	return len(file.FileID) > 0 && len(file.ParentRev) == 0
}

// Remove commits the removals and drops the records of the files the server removed.
func (s *Sender) Remove(ctx context.Context, removals []transfer.FileRecord) error {
	if len(removals) == 0 {
		return nil
	}
	outcomes, err := s.deps.Remove.Execute(ctx, transfer.RemoveInput{Vault: s.target.Vault, Records: removals})
	if err != nil {
		return err
	}
	for _, outcome := range outcomes {
		if outcome.Status == transfer.Committed {
			s.state.DeleteRecord(outcome.FileID)
			s.state.AddRemoved(vaultlink.CreateRemovedFile(outcome.FileID, outcome.Path, outcome.RevID, outcome.Record.Version+1, s.deps.Clock.Now()))
		}
	}
	return nil
}
