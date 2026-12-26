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
	stop      func() bool
	retention *deviceRetention
	report    func(vaultID, chatID string, err error)
}

type deviceRetention struct {
	mu     sync.Mutex
	policy *retention.Policy
}

func NewVaults(open func(string) ports.Records, clock ports.Clock) *Vaults {
	return &Vaults{mu: sync.Mutex{}, stores: map[string]*Archive{}, open: open, clock: clock, done: make(chan struct{}),
		search: SearchPreference{IsEnabled: true, Revision: 0}, index: nil, queues: map[string]*publicationQueue{},
		stop: nil, retention: &deviceRetention{mu: sync.Mutex{}, policy: nil}, report: nil}
}

// SetReport receives the unreadable chats of the vaults opened after the call.
func (v *Vaults) SetReport(report func(vaultID, chatID string, err error)) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.report = report
}

func (v *Vaults) Close() error {
	stopPublications(v)
	return nil
}

func stopPublications(v *Vaults) {
	v.mu.Lock()
	defer v.mu.Unlock()
	select {
	case <-v.done:
	default:
		if v.stop != nil {
			v.stop()
		}
		close(v.done)
		for _, queue := range v.queues {
			queue.mu.Lock()
			queue.isEnabled = false
			queue.clearStatus = clearNone
			queue.setGeneration(0)
			queue.mu.Unlock()
		}
	}
}

func (v *Vaults) GetArchive(ctx context.Context, id string) *Archive {
	v.retention.mu.Lock()
	defer v.retention.mu.Unlock()
	return getArchive(ctx, v, id, true)
}

func getArchive(ctx context.Context, v *Vaults, id string, activate bool) *Archive {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.stores[id] == nil {
		v.stores[id] = NewWithRetention(id, v.open(id), v.clock, v.retention.getPolicy())
		v.stores[id].done = v.done
		if report := v.report; report != nil {
			v.stores[id].report = func(chatID string, err error) { report(id, chatID, err) }
		}
	}
	a := v.stores[id]
	if activate && !a.isOpen {
		a.isOpen = true
		startPublication(ctx, v, a)
		go runExpiry(context.WithoutCancel(ctx), a)
	}
	return a
}

// SetIndex attaches the host collection once, including vaults already opened.
func (v *Vaults) SetIndex(ctx context.Context, index ports.Index) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if index == nil || v.index != nil || v.isClosed() || ctx.Err() != nil {
		return
	}
	if v.stop == nil {
		v.stop = context.AfterFunc(ctx, func() { stopPublications(v) })
	}
	v.index = index
	for _, a := range v.stores {
		if a.isOpen {
			startPublication(ctx, v, a)
		}
	}
}

func startPublication(ctx context.Context, v *Vaults, a *Archive) {
	if v.index == nil || v.isClosed() {
		return
	}
	q := newPublicationQueue(a)
	q.index = v.index
	q.isEnabled = v.search.IsEnabled
	if !v.search.IsEnabled {
		q.clearStatus = clearPending
	}
	v.queues[a.vaultID] = q
	worker := publicationWorker{queue: q}
	go worker.run(context.WithoutCancel(ctx), a)
}

// CheckIndex wakes publication after a change to this vault's index.
func (v *Vaults) CheckIndex(ctx context.Context, id string) {
	v.GetArchive(ctx, id)
	v.mu.Lock()
	q := v.queues[id]
	v.mu.Unlock()
	if q == nil {
		return
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	close(q.changed)
	q.changed = make(chan struct{})
}

func (v *Vaults) isClosed() bool {
	select {
	case <-v.done:
		return true
	default:
		return false
	}
}
