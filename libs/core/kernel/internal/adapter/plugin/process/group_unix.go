//go:build unix

package process

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// KillGroup kills the process and every process of the group it leads, the processes it started included. A
// process or group that no longer runs is no error. A reaped process is not killed, nor its group: the system may
// have given its id to another group. The caller must not reap the process meanwhile; lifecycle.Group serializes
// the two.
func KillGroup(proc *os.Process) error {
	if err := proc.Signal(unix.Signal(0)); errors.Is(err, os.ErrProcessDone) {
		return nil
	}
	if err := KillProcessGroup(proc.Pid); err != nil {
		return err
	}
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}

// KillProcessGroup kills every process of the group pgid. The caller keeps the leader of the group unreaped, so the
// id still names that group.
func KillProcessGroup(pgid int) error {
	// macOS answers EPERM for a group whose processes have all exited and wait to be reaped.
	if err := unix.Kill(-pgid, unix.SIGKILL); err != nil && !errors.Is(err, unix.ESRCH) && !errors.Is(err, unix.EPERM) {
		return fmt.Errorf("kill process group %d: %w", pgid, err)
	}
	return nil
}
