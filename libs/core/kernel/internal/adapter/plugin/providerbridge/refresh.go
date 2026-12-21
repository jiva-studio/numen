package providerbridge

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// RefreshLimit is how long a refresh in the background may take to open the provider and read the options.
const RefreshLimit = 30 * time.Second

// Background runs the detections and refreshes the host starts on its own, each on a goroutine of its own, until
// the host stops. Stop cancels them and waits for them to end, so none of them reads or writes the files of the host
// after it.
type Background struct {
	mu        sync.Mutex
	ctx       context.Context
	cancel    context.CancelFunc
	isStopped bool
	running   sync.WaitGroup
}

// NewBackground returns the background work of a host that has not stopped.
func NewBackground() *Background {
	ctx, cancel := context.WithCancel(context.Background())
	return &Background{ctx: ctx, cancel: cancel}
}

// RunRefresh runs work on a goroutine of its own, within RefreshLimit.
func (b *Background) RunRefresh(work func(ctx context.Context)) {
	b.run(plugin.WhoConnections, RefreshLimit, work)
}

// Stop cancels the work that runs and waits for it to end. Work started after it does not run.
func (b *Background) Stop() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.isStopped = true
	b.mu.Unlock()
	b.cancel()
	b.running.Wait()
}

func (b *Background) run(who string, limit time.Duration, work func(ctx context.Context)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.isStopped {
		return
	}
	b.running.Go(func() {
		ctx, cancel := context.WithTimeout(plugin.WithBackground(b.ctx, who), limit)
		defer cancel()
		work(ctx)
	})
}
