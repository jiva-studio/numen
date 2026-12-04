package push

import (
	"slices"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

// Pass is what the pushes of one pass over a vault send and learn: the shares whose keys seal the files, the files
// in conflict that wait, whether the pushes had work and whether the server accepted any of it, whether it refused a
// revision sealed under an old key of a share, the files whose names clash, and the files whose body the storage
// rejected, as the link keeps them and as they are now.
type Pass struct {
	id           domain.VaultID
	shares       []share.Root
	conflicts    []string
	isSent       bool
	isAccepted   bool
	isStaleEpoch bool
	clashes      []string
	failures     []vaultlink.UploadFailure
	kept         []vaultlink.UploadFailure
}

// NewPass returns the pushes of a pass over the vault with its shares and the files in conflict.
func NewPass(id domain.VaultID, shares []share.Root, conflicts []string) *Pass {
	return &Pass{
		id: id, shares: shares, conflicts: conflicts, isSent: false, isAccepted: false, isStaleEpoch: false, clashes: nil, failures: nil, kept: nil,
	}
}

// GetShares returns the shares of the vault, read again when the server refused a revision sealed under an old key.
func (p *Pass) GetShares() []share.Root { return p.shares }

// IsSent reports whether the pushes had changes to send.
func (p *Pass) IsSent() bool { return p.isSent }

// IsAccepted reports whether the server accepted a change of the pushes.
func (p *Pass) IsAccepted() bool { return p.isAccepted }

// CountClashes returns how many files the server did not take because their names match other names.
func (p *Pass) CountClashes() int { return len(p.clashes) }

// GetFailures returns the files whose body the storage rejected.
func (p *Pass) GetFailures() []vaultlink.UploadFailure { return p.failures }

// holdBack keeps the failures of kept whose file changed and returns the changes without the files that wait
// after their body was rejected.
func (p *Pass) holdBack(kept []vaultlink.UploadFailure, changes []transfer.Change, now time.Time) []transfer.Change {
	p.kept = kept
	p.failures = slices.DeleteFunc(slices.Clone(kept), func(failure vaultlink.UploadFailure) bool {
		return !slices.ContainsFunc(changes, func(change transfer.Change) bool { return change.Path == failure.Path })
	})
	return slices.DeleteFunc(slices.Clone(changes), func(change transfer.Change) bool {
		return slices.ContainsFunc(p.failures, func(failure vaultlink.UploadFailure) bool {
			return failure.Path == change.Path && failure.IsWaiting(change.Hash, now)
		})
	})
}

func (p *Pass) recordFailures(changes []transfer.Change, outcomes []ports.CommitOutcome, clock ports.Clock) {
	for _, outcome := range outcomes {
		if outcome.Status != transfer.Committed && outcome.Status != transfer.StorageRejected {
			continue
		}
		p.failures = slices.DeleteFunc(p.failures, func(failure vaultlink.UploadFailure) bool { return failure.Path == outcome.Path })
		at := slices.IndexFunc(changes, func(change transfer.Change) bool { return change.Path == outcome.Path })
		if outcome.Status == transfer.StorageRejected && at >= 0 {
			p.failures = append(p.failures, vaultlink.UploadFailure{
				Path: outcome.Path, Hash: changes[at].Hash, Reason: outcome.Failure.Error(), FailedAt: clock.Now().Unix(),
			})
		}
	}
}

func (p *Pass) markStaleEpoch(outcomes []ports.CommitOutcome) {
	p.isStaleEpoch = p.isStaleEpoch || slices.ContainsFunc(outcomes, func(o ports.CommitOutcome) bool { return o.Status == transfer.StaleEpoch })
}

func (p *Pass) recordClashes(outcomes []ports.CommitOutcome) {
	for _, outcome := range outcomes {
		if outcome.Status == transfer.CaseClash && !slices.Contains(p.clashes, outcome.Path) {
			p.clashes = append(p.clashes, outcome.Path)
		}
	}
}

func (p *Pass) apply(records []transfer.FileRecord, outcomes []ports.CommitOutcome) []transfer.FileRecord {
	for _, outcome := range outcomes {
		if outcome.Status == transfer.Committed {
			p.isAccepted = true
			records = setRecord(records, outcome.Record)
		}
	}
	return records
}
