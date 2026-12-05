//go:build !unix && !windows

package process

import (
	"context"
	"os/exec"
)

func setProcessGroup(_ context.Context, running *exec.Cmd, _ Timer, _ func(what string, err error)) (release func()) {
	running.WaitDelay = stopGrace
	return func() {}
}
