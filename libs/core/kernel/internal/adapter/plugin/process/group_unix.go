//go:build unix

package process

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// CreateGroup does nothing here: the process started as the leader of a process group of its own.
func CreateGroup(_ int) error {
	return nil
}

// KillGroup kills the process and every process of the group it leads, the processes it started included. A
// process or group that no longer runs is no error. macOS answers EPERM for a group whose processes have all
// exited and wait to be reaped.
func KillGroup(proc *os.Process) error {
	if err := unix.Kill(-proc.Pid, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) && !errors.Is(err, unix.EPERM) {
		return fmt.Errorf("kill process group %d: %w", proc.Pid, err)
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}
