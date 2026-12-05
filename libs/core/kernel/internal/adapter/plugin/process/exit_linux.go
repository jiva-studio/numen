package process

import (
	"errors"

	"golang.org/x/sys/unix"
)

// waitExit blocks until the child process with the pid has exited and leaves it unreaped.
func waitExit(pid int) error {
	var info unix.Siginfo
	for {
		err := unix.Waitid(unix.P_PID, pid, &info, unix.WEXITED|unix.WNOWAIT, nil)
		if !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}
