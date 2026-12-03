package hold

import (
	"context"
	"strconv"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// LockHold is the longest a plugin holds the writers of a vault. A plugin that goes without releasing
// them must not stop the vault being written.
const LockHold = 2 * time.Minute

// Locks holds the writers of a vault for a plugin until the plugin releases them or the hold ends.
type Locks struct {
	locks vaultport.VaultLocks
	timer machineport.Timer
	hold  time.Duration

	mu     sync.Mutex
	leases map[string]hold
	count  int
}

type hold struct {
	release    func()
	stopExpiry func() bool
}

// NewLocks returns the use case over the locks of the vaults. A hold ends holdFor after it began, as the
// timer counts it; LockHold is the longest an installation grants.
func NewLocks(locks vaultport.VaultLocks, timer machineport.Timer, holdFor time.Duration) *Locks {
	return &Locks{locks: locks, timer: timer, hold: holdFor, leases: map[string]hold{}}
}

// Execute waits while another holder has the writers of the vault, holds them, and returns the id of
// the hold. A caller whose context ends as the lock is granted gets the error and holds nothing. A
// caller that goes after Execute returns never learns the id, so its hold lasts until the hold ends.
func (u *Locks) Execute(ctx context.Context, v domain.Vault) (string, error) {
	release, err := u.locks.Lock(ctx, v)
	if err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		release()
		return "", ctx.Err()
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.count++
	id := "lock-" + strconv.Itoa(u.count)
	u.leases[id] = hold{release: release, stopExpiry: u.timer.Schedule(u.hold, func() { u.Release(id) })}
	return id, nil
}

// Release gives the writers back. A hold that has ended already is released and changes nothing.
func (u *Locks) Release(id string) {
	u.mu.Lock()
	one, ok := u.leases[id]
	delete(u.leases, id)
	u.mu.Unlock()
	if ok {
		one.stopExpiry()
		one.release()
	}
}
