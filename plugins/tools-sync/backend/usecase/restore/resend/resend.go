// Package resend sends again the files of a vault a recovery found lost on the server, and the removals of the files
// it found removed on this device, and keeps the records of the vault in step with what the server committed.
package resend

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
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

// Sender sends the files of a recovery.
type Sender struct{ deps Deps }

// NewSender returns the sender over the dependencies.
func NewSender(deps Deps) *Sender { return &Sender{deps: deps} }

// Send commits the files. When the server refuses a batch that holds a file recreated on top of no revision, it
// commits the files one by one, and a recreated file the server refuses again as a new file.
func (s *Sender) Send(ctx context.Context, target ports.RecoveryTarget, files []transfer.File) error {
	if len(files) == 0 {
		return nil
	}
	_, err := s.commit(ctx, target, files)
	if errors.Is(err, transfer.ErrInvalidRevision) && slices.ContainsFunc(files, isRecreated) {
		return s.sendApart(ctx, target, files)
	}
	return err
}

func (s *Sender) sendApart(ctx context.Context, target ports.RecoveryTarget, files []transfer.File) error {
	for _, file := range files {
		_, err := s.commit(ctx, target, []transfer.File{file})
		if errors.Is(err, transfer.ErrInvalidRevision) && isRecreated(file) {
			err = s.sendAsNew(ctx, target, file)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Sender) sendAsNew(ctx context.Context, target ports.RecoveryTarget, file transfer.File) error {
	old := file.FileID
	file.FileID = nil
	outcomes, err := s.commit(ctx, target, []transfer.File{file})
	if err != nil || len(outcomes) != 1 || !slices.Contains([]transfer.CommitStatus{transfer.Committed, transfer.StorageRejected, transfer.TooLarge}, outcomes[0].Status) {
		return err
	}
	target.Records.Remove(old)
	return s.deps.Records.WriteRecords(ctx, target.VaultID, target.Records.List())
}

func (s *Sender) commit(ctx context.Context, target ports.RecoveryTarget, files []transfer.File) ([]ports.CommitOutcome, error) {
	outcomes, err := s.deps.Commit.Execute(ctx, ports.CommitInput{VaultID: target.VaultID, Vault: target.Vault, Files: files, Shares: target.Shares})
	if err != nil {
		return nil, err
	}
	for i, outcome := range outcomes {
		switch outcome.Status {
		case transfer.Committed:
			target.Records.Set(outcome.Record)
		case transfer.StorageRejected, transfer.TooLarge:
			leaveForPush(target.Records, files[i])
		case transfer.ParentMismatch, transfer.PathTaken, transfer.CaseClash, transfer.StaleEpoch:
		}
	}
	return outcomes, nil
}

func leaveForPush(records *transfer.Table, file transfer.File) {
	if len(file.ParentRev) == 0 {
		records.Remove(file.FileID)
		return
	}
	record := transfer.NewEmptyRecord()
	record.FileID, record.Path, record.HeadRev, record.Version = file.FileID, file.Path, file.ParentRev, file.ParentVersion
	records.Set(record)
}

func isRecreated(file transfer.File) bool {
	return len(file.FileID) > 0 && len(file.ParentRev) == 0
}

// Remove commits the removals, drops the records of the files the server removed and returns their removals.
func (s *Sender) Remove(ctx context.Context, target ports.RecoveryTarget, removals []transfer.FileRecord) ([]vaultlink.RemovedFile, error) {
	if len(removals) == 0 {
		return nil, nil
	}
	outcomes, err := s.deps.Remove.Execute(ctx, transfer.RemoveInput{Vault: target.Vault, Records: removals})
	if err != nil {
		return nil, err
	}
	var removed []vaultlink.RemovedFile
	for _, outcome := range outcomes {
		if outcome.Status == transfer.Committed {
			target.Records.Remove(outcome.FileID)
			removed = append(removed, vaultlink.CreateRemovedFile(outcome.FileID, outcome.Path, outcome.RevID, outcome.Record.Version+1, s.deps.Clock.Now()))
		}
	}
	return removed, nil
}
