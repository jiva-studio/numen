//go:build unix

package process

import (
	"errors"
	"fmt"
	"os"
	"sync"

	"golang.org/x/sys/unix"
)

// Group is a plugin process and the processes it starts: the process leads a process group of its own. The group
// is killed only while its leader is unreaped, because the unreaped leader keeps the group id reserved; once the
// leader is reaped, the system may give the id to another group.
type Group struct {
	mu       sync.Mutex
	process  *os.Process
	isReaped bool
}

// NewGroup returns the group the process leads; the process started as the leader of a process group of its own.
func NewGroup(proc *os.Process) (*Group, error) {
	return &Group{process: proc}, nil
}

// Wait waits for the process to exit, kills the processes of its group that still run, and then reaps the process.
// Where the exit cannot be awaited without reaping, the process is reaped and its group is not killed.
func (g *Group) Wait() (*os.ProcessState, error) {
	if err := waitExit(g.process.Pid); err != nil {
		state, waitErr := g.process.Wait()
		g.mu.Lock()
		defer g.mu.Unlock()
		g.isReaped = true
		return state, errors.Join(fmt.Errorf("wait for the exit of process %d: %w", g.process.Pid, err), waitErr)
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	killErr := killProcessGroup(g.process.Pid)
	state, err := g.process.Wait()
	g.isReaped = true
	return state, errors.Join(killErr, err)
}

// Kill kills the process and every process of its group. A reaped process is no longer killed.
func (g *Group) Kill() error {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.isReaped {
		return nil
	}
	return KillGroup(g.process)
}

// KillGroup kills the process and every process of the group it leads, the processes it started included. A
// process or group that no longer runs is no error. A reaped process is not killed, nor its group: the system may
// have given its id to another group. The caller must not reap the process meanwhile; Group serializes the two.
func KillGroup(proc *os.Process) error {
	if err := proc.Signal(unix.Signal(0)); errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	if err := killProcessGroup(proc.Pid); err != nil {
		return err
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}

// killProcessGroup ignores EPERM: macOS answers it for a group whose processes have all exited and wait to be
// reaped.
func killProcessGroup(pgid int) error {
	if err := unix.Kill(-pgid, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) && !errors.Is(err, unix.EPERM) {
		return fmt.Errorf("kill process group %d: %w", pgid, err)
	}
	return nil
}
