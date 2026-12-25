package archive

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

const publicationTimeout = 30 * time.Second

type publicationWorker struct {
	queue *publicationQueue
}

func (w publicationWorker) run(ctx context.Context, a *Archive) {
	var delay time.Duration
	for ctx.Err() == nil {
		archive, policy := w.getSignals(a)
		select {
		case <-a.done:
			return
		default:
		}
		call, stop := context.WithTimeout(ctx, publicationTimeout)
		worked, err := w.reconcile(call)
		stop()
		if err == nil && worked {
			delay = 0
			continue
		}
		delay = getPublicationDelay(delay, err)
		if err := waitForPublication(ctx, a, archive, policy, delay); err != nil {
			return
		}
	}
}

func (w publicationWorker) getSignals(a *Archive) (<-chan struct{}, <-chan struct{}) {
	q := w.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.changed, q.changed
}

func getPublicationDelay(previous time.Duration, err error) time.Duration {
	if err == nil {
		return time.Minute
	}
	return min(time.Minute, max(time.Second, previous*2))
}

func (w publicationWorker) reconcile(ctx context.Context) (bool, error) {
	q := w.queue
	ctx, stop := q.start(ctx)
	defer stop()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	q.mu.Lock()
	isEnabled, needsClear := q.isEnabled, q.clearStatus == clearPending
	q.mu.Unlock()
	if needsClear {
		return w.clearIndex(ctx)
	}
	if !isEnabled {
		return false, nil
	}
	generation, err := q.index.Open(ctx, q.source.vaultID)
	if err != nil {
		return false, err
	}
	if err := w.acceptGeneration(ctx, generation); err != nil {
		return false, err
	}
	return q.publishNext(ctx, func(ctx context.Context, job publication) error {
		return q.index.Publish(ctx, ports.Publication(job))
	})
}

func (w publicationWorker) clearIndex(ctx context.Context) (bool, error) {
	q := w.queue
	if err := q.index.Clear(ctx, q.source.vaultID); err != nil {
		return false, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	q.clearStatus = clearNone
	return true, nil
}

func (w publicationWorker) acceptGeneration(ctx context.Context, generation uint64) error {
	q := w.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if generation == 0 {
		return conversation.ErrConflict
	}
	if q.generation != generation {
		q.reset(generation)
	}
	return nil
}

func waitForPublication(ctx context.Context, a *Archive, archive, policy <-chan struct{}, delay time.Duration) error {
	retry := a.clock.StartTimer(delay)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-a.done:
		return context.Canceled
	case <-archive:
	case <-policy:
	case <-retry:
	}
	return nil
}
