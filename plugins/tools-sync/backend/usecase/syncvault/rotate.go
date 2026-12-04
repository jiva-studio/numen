package syncvault

import (
	"context"

	"github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/share"
)

func (p *pass) rotateDueKeys(ctx context.Context) error {
	isDue := false
	for _, root := range p.shares {
		if !root.IsRotationDue() {
			continue
		}
		isDue = true
		if _, err := p.use.steps.Rotate.Execute(ctx, p.id, root); err != nil {
			return err
		}
	}
	if isDue {
		shares, err := p.use.steps.Shares.Execute(ctx, p.id)
		if err != nil {
			return err
		}
		p.shares = shares
	}
	var pending []string
	for _, root := range p.shares {
		if root.IsRotationDue() {
			pending = append(pending, root.Folder)
		}
	}
	if len(pending) == 0 {
		return p.use.reports.health.Clear(ctx, getKey(keyRotationPending, p.id))
	}
	// A share still due holds every write of the pass: a new revision would go under the key the revoked device holds.
	return share.RotationPendingError{Folders: pending}
}
