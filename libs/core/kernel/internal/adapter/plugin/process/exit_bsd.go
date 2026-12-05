//go:build darwin || dragonfly || freebsd || netbsd || openbsd

package process

import (
	"errors"
	"fmt"

	"golang.org/x/sys/unix"
)

// waitExit blocks until the child process with the pid has exited and leaves it unreaped. darwin has no waitid in
// golang.org/x/sys/unix, and its waitid returns for a stopped process even with WEXITED (golang/go#19314), so
// the exit is awaited with kqueue. The kernel answers ESRCH for a process that has begun to exit, before it posts
// NOTE_EXIT, so no exit is missed.
func waitExit(pid int) (err error) {
	queue, err := unix.Kqueue()
	if err != nil {
		return fmt.Errorf("create kqueue: %w", err)
	}
	defer func() { err = errors.Join(err, unix.Close(queue)) }()
	changes := make([]unix.Kevent_t, 1)
	unix.SetKevent(&changes[0], pid, unix.EVFILT_PROC, unix.EV_ADD|unix.EV_ONESHOT)
	changes[0].Fflags = unix.NOTE_EXIT
	events := make([]unix.Kevent_t, 1)
	for {
		n, err := unix.Kevent(queue, changes, events, nil)
		switch {
		case errors.Is(err, unix.EINTR):
			continue
		case errors.Is(err, unix.ESRCH):
			return nil
		case err != nil:
			return fmt.Errorf("wait for process %d on kqueue: %w", pid, err)
		case n == 1 && events[0].Flags&unix.EV_ERROR != 0 && unix.Errno(events[0].Data) != unix.ESRCH:
			return fmt.Errorf("wait for process %d on kqueue: %w", pid, unix.Errno(events[0].Data))
		}
		return nil
	}
}
