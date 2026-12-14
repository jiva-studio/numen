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

// canMakeUserNamespaces reports whether a process of this user can make an unprivileged user
// namespace and map itself into it, which is what WebKit's bubblewrap sandbox does. A child is
// started in a new user namespace and writes its own uid map from inside: where the kernel forbids
// the namespace the start fails, and where AppArmor lets the namespace be made but takes its
// capabilities, as on Ubuntu 24.04, the write fails.
func canMakeUserNamespaces() bool {
	ctx, cancel := context.WithTimeout(context.Background(), userNamespaceProbeTimeout)
	defer cancel()
	probe := exec.CommandContext(ctx, "/bin/sh", "-c", `echo "0 $1 1" > /proc/self/uid_map`, "sh", strconv.Itoa(os.Getuid()))
	probe.Env = []string{}
	probe.SysProcAttr = &syscall.SysProcAttr{Cloneflags: syscall.CLONE_NEWUSER}
	return probe.Run() == nil
}
