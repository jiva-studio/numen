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

// The worker observes both change signals before reading the durable queue.
func (w publicationWorker) run(ctx context.Context) {
	var delay time.Duration
	for ctx.Err() == nil {
		archive, policy := w.getSignals()
		call, stop := context.WithTimeout(ctx, publicationTimeout)
		worked, err := w.reconcile(call)
		stop()
		if err == nil && worked {
			delay = 0
			continue
		}
		delay = getPublicationDelay(delay, err)
		if err := w.wait(ctx, archive, policy, delay); err != nil {
			return
		}
	}
}

func (w publicationWorker) getSignals() (<-chan struct{}, <-chan struct{}) {
	q := w.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	q.archive.mu.Lock()
	defer q.archive.mu.Unlock()
	return q.archive.changed, q.changed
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
	q.mu.Lock()
	preference, clear := q.preference, q.needsClear
	q.mu.Unlock()
	if clear {
		return w.clear(ctx)
	}
	if !preference.IsEnabled {
		return false, nil
	}
	generation, err := q.index.Open(ctx, q.archive.vaultID)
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

func (w publicationWorker) clear(ctx context.Context) (bool, error) {
	q := w.queue
	if err := q.index.Clear(ctx, q.archive.vaultID); err != nil {
		return false, err
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return false, err
	}
	q.needsClear = false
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

func (w publicationWorker) wait(ctx context.Context, archive, policy <-chan struct{}, delay time.Duration) error {
	q := w.queue
	retry := q.archive.clock.StartTimer(delay)
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-q.archive.done:
		return context.Canceled
	case <-archive:
	case <-policy:
	case <-retry:
	}
	return nil
}
