//go:build windows

package process

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

func setProcessGroup(ctx context.Context, running *exec.Cmd, _ Timer, _ func(what string, err error)) (release func()) {
	running.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
	running.Cancel = func() error {
		// Cancel runs once ctx is done, so taskkill runs under ctx without its cancellation.
		kill := exec.CommandContext(context.WithoutCancel(ctx), getTaskkillPath(), "/T", "/F", "/PID", strconv.Itoa(running.Process.Pid))
		if err := kill.Run(); err != nil {
			return running.Process.Kill()
		}
		return nil
	}
	running.WaitDelay = stopGrace
	return func() {}
}

func getTaskkillPath() string {
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "taskkill.exe")
}
