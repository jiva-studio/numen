//go:build linux

package launchenv

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"syscall"
	"time"
)

const userNamespaceProbeTimeout = 3 * time.Second

func canMakeUserNamespaces() bool {
	ctx, cancel := context.WithTimeout(context.Background(), userNamespaceProbeTimeout)
	defer cancel()
	probe := exec.CommandContext(ctx, "/bin/sh", "-c", `echo "0 $1 1" > /proc/self/uid_map`, "sh", strconv.Itoa(os.Getuid()))
	probe.Env = []string{}
	probe.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	return probe.Run() == nil
}
