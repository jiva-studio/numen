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

func kill(cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	// Cancel runs after the context of the command is done, so taskkill runs under a context of its own.
	ended := exec.CommandContext(context.Background(), getTaskkillPath(), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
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
