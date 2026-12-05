//go:build !unix && !windows

package process

import (
	"context"
	"os/exec"
)

func setProcessGroup(_ context.Context, running *exec.Cmd) {
	running.WaitDelay = stopGrace
}
