//go:build windows

package codexcli

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

func detach(*exec.Cmd) {}

func kill(ctx context.Context, cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// Cancel runs once ctx is done, so taskkill runs under ctx without its cancellation.
	ended := exec.CommandContext(context.WithoutCancel(ctx), getTaskkillPath(), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	if ended == nil {
		return nil
	}
	if err := cmd.Process.Kill(); err != nil {
		return err
	}
	return ended
}

func getTaskkillPath() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "taskkill.exe")
}
