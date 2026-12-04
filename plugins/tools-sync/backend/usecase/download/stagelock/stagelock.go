// Package stagelock serializes the work on the kept downloads of a vault and keeps a staged file in use from the sweep.
package stagelock

import (
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// Locks are the lock of the kept downloads of each vault and the count of the holds of each staged file.
type Locks struct {
	mu     sync.Mutex
	held   map[domain.VaultID]map[string]int
	vaults map[domain.VaultID]*sync.Mutex
}

// NewLocks returns locks with no hold.
func NewLocks() *Locks {
	return &Locks{mu: sync.Mutex{}, held: map[domain.VaultID]map[string]int{}, vaults: map[domain.VaultID]*sync.Mutex{}}
}

// Hold keeps the staged file of the name in the vault in use until the returned function is called.
func (l *Locks) Hold(vault domain.VaultID, name string) func() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.held[vault] == nil {
		l.held[vault] = map[string]int{}
	}
	l.held[vault][name]++
	return func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.held[vault][name]--; l.held[vault][name] <= 0 {
			delete(l.held[vault], name)
		}
	}
}

// IsHeld reports whether a hold keeps the staged file of the name in the vault in use.
func (l *Locks) IsHeld(vault domain.VaultID, name string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.held[vault][name] > 0
}

// LockEntries takes the lock of the kept downloads of the vault and returns the function that releases it.
func (l *Locks) LockEntries(vault domain.VaultID) func() {
	l.mu.Lock()
	lock, isKnown := l.vaults[vault]
	if !isKnown {
		lock = &sync.Mutex{}
		l.vaults[vault] = lock
	}
	l.mu.Unlock()
	lock.Lock()
	return lock.Unlock
}
