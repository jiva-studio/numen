package archive

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Vaults gives all windows of a vault the same write guard and change stream.
type Vaults struct {
	mu     sync.Mutex
	stores map[string]*Archive
	open   func(string) ports.Records
	clock  ports.Clock
	done   chan struct{}
	search SearchPreference
	index  ports.Index
	queues map[string]*publicationQueue
	ctx    context.Context
	cancel context.CancelFunc
}

func NewVaults(open func(string) ports.Records, clock ports.Clock) *Vaults {
	return &Vaults{mu: sync.Mutex{}, stores: map[string]*Archive{}, open: open, clock: clock, done: make(chan struct{}),
		search: SearchPreference{IsEnabled: true, Revision: 0}, index: nil, queues: map[string]*publicationQueue{},
		ctx: nil, cancel: nil}
}

func (v *Vaults) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	select {
	case <-v.done:
	default:
		if v.cancel != nil {
			v.cancel()
		}
		close(v.done)
	}
	return nil
}

func (v *Vaults) GetArchive(id string) *Archive {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stores[id] == nil {
		v.stores[id] = New(id, v.open(id), v.clock)
		v.stores[id].done = v.done
		v.startPublication(v.stores[id])
	}
	return v.stores[id]
}

// SetIndex attaches the host collection once, including vaults already opened.
func (v *Vaults) SetIndex(ctx context.Context, index ports.Index) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if index == nil || v.index != nil {
		return
	}
	select {
	case <-v.done:
		return
	default:
	}
	v.ctx, v.cancel = context.WithCancel(ctx)
	v.index = index
	for _, a := range v.stores {
		v.startPublication(a)
	}
}

func (v *Vaults) startPublication(a *Archive) {
	if v.index == nil || v.ctx.Err() != nil {
		return
	}
	q := newPublicationQueue(a)
	q.index = v.index
	q.preference = v.search
	q.needsClear = !v.search.IsEnabled
	v.queues[a.vaultID] = q
	worker := publicationWorker{queue: q}
	go worker.run(v.ctx)
}
