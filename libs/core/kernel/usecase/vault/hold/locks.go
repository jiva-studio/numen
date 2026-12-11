package hold

import (
	"context"
	"encoding/hex"
	"fmt"
	"io"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
	"github.com/jiva-studio/numen/libs/core/kernel/port/vaultport"
)

// LockHold is the longest a plugin holds the writers of a vault. A plugin that goes without releasing
// them must not stop the vault being written.
const LockHold = 2 * time.Minute

const lockIDBytes = 16

// Locks holds the writers of a vault for a plugin until the plugin releases them or the hold ends.
type Locks struct {
	locks   vaultport.VaultLocks
	timer   machineport.Timer
	entropy machineport.Entropy
	hold    time.Duration

	mu         sync.Mutex
	leases     map[string]hold
	generation map[string]uint64
}

type hold struct {
	owner      string
	release    func()
	stopExpiry func() bool
}

// NewLocks returns the use case over the locks of the vaults. A hold ends holdFor after it began, as the
// timer counts it; LockHold is the longest an installation grants.
func NewLocks(locks vaultport.VaultLocks, timer machineport.Timer, entropy machineport.Entropy, holdFor time.Duration) *Locks {
	return &Locks{
		locks:      locks,
		timer:      timer,
		entropy:    entropy,
		hold:       holdFor,
		leases:     map[string]hold{},
		generation: map[string]uint64{},
	}
}

// Execute waits while another holder has the writers of the vault, holds them for owner, and returns the
// id of the hold. A caller whose context ends or whose owner is cleared during acquisition gets an error
// and holds nothing.
func (u *Locks) Execute(ctx context.Context, owner string, v domain.Vault) (string, error) {
	u.mu.Lock()
	gen := u.generation[owner]
	u.mu.Unlock()

	release, err := u.locks.Lock(ctx, v)
	if err != nil {
		return "", err
	}
	id, err := u.createID()
	if err != nil {
		release()
		return "", err
	}
	u.mu.Lock()
	if ctx.Err() != nil {
		u.mu.Unlock()
		release()
		return "", ctx.Err()
	}
	if u.generation[owner] != gen {
		u.mu.Unlock()
		release()
		return "", context.Canceled
	}
	u.leases[id] = hold{
		owner:      owner,
		release:    release,
		stopExpiry: u.timer.Schedule(u.hold, func() { u.Release(owner, id) }),
	}
	u.mu.Unlock()
	return id, nil
}

func (u *Locks) createID() (string, error) {
	var raw [lockIDBytes]byte
	if _, err := io.ReadFull(u.entropy, raw[:]); err != nil {
		return "", fmt.Errorf("create vault lock id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}

// Release gives the writers back when the hold belongs to owner.
func (u *Locks) Release(owner, id string) {
	u.mu.Lock()
	one, ok := u.leases[id]
	if !ok || one.owner != owner {
		u.mu.Unlock()
		return
	}
	delete(u.leases, id)
	u.mu.Unlock()
	one.stopExpiry()
	one.release()
}

// ReleaseOwner gives back every hold that belongs to owner.
func (u *Locks) ReleaseOwner(owner string) {
	u.mu.Lock()
	u.generation[owner]++
	var owned []hold
	for id, one := range u.leases {
		if one.owner == owner {
			owned = append(owned, one)
			delete(u.leases, id)
		}
	}
	u.mu.Unlock()
	for _, one := range owned {
		one.stopExpiry()
		one.release()
	}
}
