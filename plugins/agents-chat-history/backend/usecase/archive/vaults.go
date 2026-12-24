package archive

import (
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
}

func NewVaults(open func(string) ports.Records, clock ports.Clock) *Vaults {
	return &Vaults{mu: sync.Mutex{}, stores: map[string]*Archive{}, open: open, clock: clock, done: make(chan struct{}),
		search: SearchPreference{IsEnabled: true, Revision: 0}}
}

func (v *Vaults) Close() error {
	v.mu.Lock()
	defer v.mu.Unlock()
	select {
	case <-v.done:
	default:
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
	}
	return v.stores[id]
}
