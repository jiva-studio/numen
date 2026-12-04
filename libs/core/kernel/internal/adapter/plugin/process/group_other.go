//go:build !unix && !windows

package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func configureSysProcAttr(_ *exec.Cmd) {}

// CreateGroup does nothing where the platform has no process groups.
func CreateGroup(_ int) error {
	return nil
}

// KillGroup kills the process; the platform has no process groups. A process that no longer runs is no error.
func KillGroup(proc *os.Process) error {
	if err := proc.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}
