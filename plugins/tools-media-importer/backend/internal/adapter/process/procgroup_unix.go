//go:build unix

package process

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"syscall"
)

func setProcessGroup(_ context.Context, running *exec.Cmd, timer Timer, report func(what string, err error)) (release func()) {
	running.SysProcAttr = new(syscall.SysProcAttr)
	running.SysProcAttr.Setpgid = true
	var mu sync.Mutex
	var stopEscalation func() bool
	running.Cancel = func() error {
		group := -running.Process.Pid
		if err := syscall.Kill(group, syscall.SIGTERM); err != nil {
			if errors.Is(err, syscall.ESRCH) {
				return os.ErrProcessDone
			}
			return err
		}
		mu.Lock()
		defer mu.Unlock()
		stopEscalation = timer.Schedule(stopGrace, func() {
			if err := syscall.Kill(group, syscall.SIGKILL); err != nil && !errors.Is(err, syscall.ESRCH) {
				report(fmt.Sprintf("stop the process group %d", -group), err)
			}
		})
		return nil
	}
	running.WaitDelay = stopGrace
	return func() {
		mu.Lock()
		defer mu.Unlock()
		if stopEscalation != nil {
			stopEscalation()
		}
	}
}
