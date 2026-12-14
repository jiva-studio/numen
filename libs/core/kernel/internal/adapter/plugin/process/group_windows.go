package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

// configureSysProcAttr starts a plugin, a console program, without a console window: the window has no console
// for it to share, and Windows would open one for each plugin. The programs a plugin starts share its hidden console.
func configureSysProcAttr(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
}

// KillGroup kills the process alone: the processes it started share a job object only through lifecycle.Group. A
// process that no longer runs is no error: os.Process answers a kill with EINVAL once Wait has released its handle,
// and TerminateProcess answers ERROR_ACCESS_DENIED for a process that has exited.
func KillGroup(proc *os.Process) error {
	if err := proc.Kill(); err != nil && !hasExited(err) {
		return fmt.Errorf("kill process %d: %w", proc.Pid, err)
	}
	return nil
}

func hasExited(err error) bool {
	return errors.Is(err, os.ErrProcessDone) || errors.Is(err, syscall.EINVAL) || errors.Is(err, windows.ERROR_ACCESS_DENIED)
}
