//go:build unix

package process

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
)

func startIdleGroupLeader(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestLifetimeHelper$")
	cmd.Env = append(os.Environ(), lifetimeRoleEnv+"="+roleIdlePlugin)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd
}

func TestKillGroupDoesNotKillAGroupThatReusesTheIdOfAReapedProcess(t *testing.T) {
	plugin := startIdleGroupLeader(t)
	if err := plugin.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := plugin.Wait(); err == nil {
		t.Fatal("the killed plugin exited without an error")
	}
	other := startIdleGroupLeader(t)
	reaped := plugin.Process
	// The system gives the id of the reaped plugin to the group of another process.
	reaped.Pid = other.Process.Pid

	if err := KillGroup(reaped); err != nil {
		t.Fatal(err)
	}

	if err := other.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := other.Wait(); err == nil {
		t.Fatal("the terminated process exited without an error")
	}
	status, ok := other.ProcessState.Sys().(syscall.WaitStatus)
	if !ok {
		t.Fatalf("wait status of type %T", other.ProcessState.Sys())
	}
	if status.Signal() == syscall.SIGKILL {
		t.Fatalf("KillGroup of a reaped process killed process group %d, which another process now leads", other.Process.Pid)
	}
}
