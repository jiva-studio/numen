package archive

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/retention"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
)

// Vaults gives all windows of a vault the same write guard and change stream.
type Vaults struct {
	mu        sync.Mutex
	stores    map[string]*Archive
	open      func(string) ports.Records
	clock     ports.Clock
	done      chan struct{}
	search    SearchPreference
	index     ports.Index
	queues    map[string]*publicationQueue
	ctx       context.Context
	cancel    context.CancelFunc
	retention deviceRetention
}

type deviceRetention struct {
	mu       sync.Mutex
	policy   retention.Policy
	isLoaded bool
}

func NewVaults(open func(string) ports.Records, clock ports.Clock) *Vaults {
	return &Vaults{mu: sync.Mutex{}, stores: map[string]*Archive{}, open: open, clock: clock, done: make(chan struct{}),
		search: SearchPreference{IsEnabled: true, Revision: 0}, index: nil, queues: map[string]*publicationQueue{},
		ctx: nil, cancel: nil, retention: deviceRetention{}}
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
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return getArchive(v, id, true)
}

func getArchive(v *Vaults, id string, activate bool) *Archive {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stores[id] == nil {
		v.stores[id] = NewWithRetention(id, v.open(id), v.clock, v.retention.policy)
		v.stores[id].done = v.done
	}
	a := v.stores[id]
	if activate && !a.isOpen {
		a.isOpen = true
		startPublication(v, a)
		if v.ctx != nil {
			go runExpiry(v.ctx, a)
		}
	}
	return a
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
	if v.ctx == nil {
		v.ctx, v.cancel = context.WithCancel(ctx)
	}
	v.index = index
	for _, a := range v.stores {
		if a.isOpen {
			startPublication(v, a)
		}
	}
}

func startPublication(v *Vaults, a *Archive) {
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
