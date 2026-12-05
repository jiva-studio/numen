//go:build !unix && !windows

package lifecycle

import (
	"os"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
)

// Group is a plugin process; the platform has no process groups.
type Group struct {
	mu       sync.Mutex
	process  *os.Process
	isReaped bool
}

// NewGroup returns a group of the process alone.
func NewGroup(proc *os.Process) (*Group, error) {
	return &Group{process: proc}, nil
}

// Wait waits for the process to exit and reaps it.
func (g *Group) Wait() (*os.ProcessState, error) {
	state, err := g.process.Wait()
	g.mu.Lock()
	defer g.mu.Unlock()
	g.isReaped = true
	return state, err
}

// Kill kills the process. A reaped process is no longer killed.
func (g *Group) Kill() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.isReaped {
		return nil
	}
	return process.KillGroup(g.process)
}
