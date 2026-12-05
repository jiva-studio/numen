//go:build !unix && !windows

package process

import (
	"context"
	"os/exec"
)

func detach(*exec.Cmd) {}

func kill(_ context.Context, cmd *exec.Cmd) error {
	if cmd.Process == nil {
		return nil
	}
	return cmd.Process.Kill()
}
