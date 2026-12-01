package syncvault

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/transfer"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
)

func (p *pass) holdBackRejected(ctx context.Context, changes []transfer.Change) ([]transfer.Change, error) {
	link, err := p.use.deps.State.ReadLink(ctx, p.id)
	if err != nil {
		return nil, err
	}
	p.keptFailures = link.UploadFailures
	p.failures = slices.DeleteFunc(slices.Clone(link.UploadFailures), func(failure vaultlink.UploadFailure) bool {
		return !slices.ContainsFunc(changes, func(change transfer.Change) bool { return change.Path == failure.Path })
	})
	now := p.use.deps.Clock.Now()
	return slices.DeleteFunc(slices.Clone(changes), func(change transfer.Change) bool {
		return slices.ContainsFunc(p.failures, func(failure vaultlink.UploadFailure) bool {
			return failure.Path == change.Path && failure.IsWaiting(change.Hash, now)
		})
	}), nil
}

func (p *pass) recordFailures(changes []transfer.Change, outcomes []ports.CommitOutcome) {
	for _, outcome := range outcomes {
		if outcome.Status != transfer.Committed && outcome.Status != transfer.StorageRejected {
			continue
		}
		p.failures = slices.DeleteFunc(p.failures, func(failure vaultlink.UploadFailure) bool { return failure.Path == outcome.Path })
		at := slices.IndexFunc(changes, func(change transfer.Change) bool { return change.Path == outcome.Path })
		if outcome.Status == transfer.StorageRejected && at >= 0 {
			p.failures = append(p.failures, vaultlink.UploadFailure{
				Path: outcome.Path, Hash: changes[at].Hash, Reason: outcome.Failure.Error(), FailedAt: p.use.deps.Clock.Now().Unix(),
			})
		}
	}
}

func (p *pass) writeFailures(ctx context.Context) error {
	if slices.Equal(p.failures, p.keptFailures) {
		return nil
	}
	return p.use.deps.State.UpdateLink(ctx, p.id, func(link *vaultlink.Link) error {
		link.UploadFailures = p.failures
		p.keptFailures = p.failures
		return nil
	})
}
