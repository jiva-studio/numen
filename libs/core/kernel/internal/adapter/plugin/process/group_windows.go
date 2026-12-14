package process

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"golang.org/x/sys/windows"
)

func configureSysProcAttr(cmd *exec.Cmd) {
	// A plugin is a console program and the window has no console to share: without this flag Windows opens a
	// console window for each plugin. The programs a plugin starts share its hidden console.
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
