package providerbridge

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// RefreshLimit is how long a refresh in the background may take to open the provider and read the options: the
// start of its plugin (30 s at most) and the longest read, that of a provider with a grant (40 s).
const RefreshLimit = 70 * time.Second

// Background runs the detections and refreshes the host starts on its own, each on a goroutine of its own, until
// the host stops. Stop cancels them and waits for them to end, so none of them reads or writes the files of the host
// after it.
type Background struct {
	mu        sync.Mutex
	cancels   map[*context.CancelFunc]struct{}
	isStopped bool
	running   sync.WaitGroup
}

// NewBackground returns the background work of a host that has not stopped.
func NewBackground() *Background {
	return &Background{cancels: map[*context.CancelFunc]struct{}{}}
}

// RunRefresh runs work on a goroutine of its own, within RefreshLimit.
func (b *Background) RunRefresh(work func(ctx context.Context)) {
	b.run(plugin.WhoConnections, RefreshLimit, work)
}

// RunDetection runs work on a goroutine of its own, within DetectLimit.
func (b *Background) RunDetection(work func(ctx context.Context)) {
	b.run(plugin.WhoDetection, DetectLimit, work)
}

// Stop cancels the work that runs and waits for it to end. Work started after it does not run.
func (b *Background) Stop() {
	b.mu.Lock()
	b.isStopped = true
	for cancel := range b.cancels {
		(*cancel)()
	}
	b.mu.Unlock()
	b.running.Wait()
}

func (b *Background) run(who string, limit time.Duration, work func(ctx context.Context)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.isStopped {
		return
	}
	ctx, cancel := context.WithTimeout(plugin.WithBackground(context.Background(), who), limit)
	key := &cancel
	b.cancels[key] = struct{}{}
	b.running.Go(func() {
		defer b.end(key)
		work(ctx)
	})
}

func (b *Background) end(key *context.CancelFunc) {
	b.mu.Lock()
	defer b.mu.Unlock()
	(*key)()
	delete(b.cancels, key)
}
