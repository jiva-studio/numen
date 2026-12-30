// Package permission opens and closes the way of content to the Compute server as the person decides.
package permission

import (
	"sync"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
)

// Store keeps the decision on this device.
type Store interface {
	// Read returns permission.Undecided where no decision is kept or it cannot be read.
	Read() permission.State
	Write(state permission.State) error
}

// Gate holds the decision of the person. Its methods are safe for concurrent use.
type Gate struct {
	store Store

	mu        sync.Mutex
	isRead    bool
	state     permission.State
	withdrawn chan struct{}
}

// New returns the gate over the decision store keeps. It reads the store at the first use.
func New(store Store) *Gate {
	return &Gate{store: store, mu: sync.Mutex{}, isRead: false, state: permission.Undecided, withdrawn: nil}
}

// NewOpen returns the gate of an app that asks for no permission: it is open from the start.
func NewOpen() *Gate {
	return &Gate{store: nil, mu: sync.Mutex{}, isRead: true, state: permission.Allowed, withdrawn: make(chan struct{})}
}

// GetState returns the decision.
func (g *Gate) GetState() permission.State {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	return g.state
}

// SetState takes and keeps the decision. A withdrawn permission closes the gate even where it cannot be kept, and a
// permission that cannot be kept does not open it.
func (g *Gate) SetState(state permission.State) error {
	if state != permission.Allowed && state != permission.Off {
		return permission.ErrNotADecision
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	if state == permission.Off {
		g.apply(state)
		return g.store.Write(state)
	}
	if err := g.store.Write(state); err != nil {
		return err
	}
	g.apply(state)
	return nil
}

// Open lets one request with content through: it returns a channel that closes once the permission is withdrawn, or
// permission.ErrNotAllowed.
func (g *Gate) Open() (<-chan struct{}, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.load()
	if g.state != permission.Allowed {
		return nil, permission.ErrNotAllowed
	}
	return g.withdrawn, nil
}

func (g *Gate) load() {
	if g.isRead {
		return
	}
	g.isRead = true
	g.apply(g.store.Read())
}

func (g *Gate) apply(state permission.State) {
	if state == g.state {
		return
	}
	if g.state == permission.Allowed {
		close(g.withdrawn)
	}
	if state == permission.Allowed {
		g.withdrawn = make(chan struct{})
	}
	g.state = state
}
