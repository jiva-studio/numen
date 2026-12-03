package syncvault

import (
	"context"
	"errors"

	subscriptiondomain "github.com/jiva-studio/numen/plugins/tools-sync/backend/domain/subscription"
)

func (p *pass) pullOnly(ctx context.Context) error {
	if isReady, err := p.prepare(ctx); err != nil || !isReady {
		return err
	}
	isUnsent, err := p.hasUnsent(ctx)
	if err != nil {
		return err
	}
	if isUnsent {
		return p.finishRefused(ctx)
	}
	return p.finish(ctx)
}

func (p *pass) settle(ctx context.Context, err error) error {
	err = p.use.reports.settle(ctx, p.id, err)
	if !errors.Is(err, subscriptiondomain.ErrWritesRefused) {
		return err
	}
	return p.finishRefused(ctx)
}

func (p *pass) hasUnsent(ctx context.Context) (bool, error) {
	_, changes, scan, err := p.readChanges(ctx, true)
	return err == nil && hasWork(changes, scan.Moves, scan.Removals), err
}

func (p *pass) finishRefused(ctx context.Context) error {
	status, err := p.use.deps.Progress.ReadStatus(ctx, p.id)
	if err != nil {
		return err
	}
	if err := p.writeStatus(ctx, status.LastSyncedAt, false); err != nil {
		return err
	}
	return subscriptiondomain.ErrWritesRefused
}
