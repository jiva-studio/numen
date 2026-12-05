//go:build !unix && !windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
)

// Group is a plugin process; the platform has no process groups.
type Group struct {
	mu       sync.Mutex
	process  *os.Process
	isReaped bool
}

func configureSysProcAttr(_ *exec.Cmd) {}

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
	return KillGroup(g.process)
}

// KillGroup kills the process; the platform has no process groups. A process that no longer runs is no error.
func KillGroup(proc *os.Process) error {
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}
