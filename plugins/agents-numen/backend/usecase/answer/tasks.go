package answer

import (
	"context"
	"sync"
)

// runningTasks holds the cancel of every task that has not ended, with the vault of the task.
type runningTasks struct {
	mu       sync.Mutex
	vaults   map[*context.CancelFunc]string
	isClosed bool
}

func (r *runningTasks) add(cancel *context.CancelFunc, vaultID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed {
		return false
	}
	r.vaults[cancel] = vaultID
	return true
}

func (r *runningTasks) remove(cancel *context.CancelFunc) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.vaults, cancel)
}

func (r *runningTasks) cancelVault(vaultID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for cancel, id := range r.vaults {
		if id == vaultID {
			(*cancel)()
		}
	}
}

func (r *runningTasks) close() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.isClosed = true
	for cancel := range r.vaults {
		(*cancel)()
	}
	r.vaults = map[*context.CancelFunc]string{}
}
