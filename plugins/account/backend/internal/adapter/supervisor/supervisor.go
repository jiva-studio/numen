// Package supervisor runs the loops of the plugin over the account server of the setting, one address at a time, and runs
// them again when the address changes.
package supervisor

import (
	"context"
	"log/slog"
	"sync"
)

// Start builds the loops over address that run until ctx ends.
type Start func(ctx context.Context, address string) map[string]func(context.Context) error

// Supervisor runs the loops of one address at a time.
type Supervisor struct {
	start Start

	mu      sync.Mutex
	address string
	cancel  context.CancelFunc
	done    chan struct{}
}

// New returns a supervisor that runs nothing until it is given an address.
func New(start Start) *Supervisor {
	return &Supervisor{start: start, mu: sync.Mutex{}, address: "", cancel: nil, done: nil}
}

// Configure runs the loops over address; an empty address runs none, and the address that runs is left alone.
func (s *Supervisor) Configure(address string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if address == s.address && s.cancel != nil {
		return
	}
	s.stopLocked()
	if address == "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.address, s.cancel, s.done = address, cancel, done
	var group sync.WaitGroup
	for name, run := range s.start(ctx, address) {
		group.Go(func() {
			if err := run(ctx); ctx.Err() == nil {
				slog.Warn("a loop of Numen Account ended", "loop", name, "error", err)
			}
		})
	}
	go func() {
		group.Wait()
		close(done)
	}()
}

// Stop ends the loops and waits for them.
func (s *Supervisor) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopLocked()
}

func (s *Supervisor) stopLocked() {
	if s.cancel == nil {
		return
	}
	s.cancel()
	<-s.done
	s.address, s.cancel, s.done = "", nil, nil
}
