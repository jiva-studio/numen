package syncvault

import "context"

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
	if !isDue {
		return nil
	}
	shares, err := p.use.steps.Shares.Execute(ctx, p.id)
	if err != nil {
		return err
	}
	p.shares = shares
	return nil
}
