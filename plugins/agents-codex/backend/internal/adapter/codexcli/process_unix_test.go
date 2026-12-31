//go:build unix

package codexcli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

func TestSuperviseAndWaitForExit(t *testing.T) {
	unstarted := exec.CommandContext(t.Context(), "true")
	Supervise(t.Context(), unstarted)
	if unstarted.WaitDelay != 2*time.Second || unstarted.Cancel == nil {
		t.Fatalf("Supervise WaitDelay = %v, Cancel = %v", unstarted.WaitDelay, unstarted.Cancel != nil)
	}
	if unstarted.SysProcAttr == nil || !unstarted.SysProcAttr.Setpgid {
		t.Errorf("expected Setpgid = true, got %+v", unstarted.SysProcAttr)
	}
	if err := unstarted.Cancel(); err != nil {
		t.Errorf("Cancel on unstarted command = %v, want nil", err)
	}

	dead := exec.CommandContext(t.Context(), "true")
	Supervise(t.Context(), dead)
	dead.Process = &os.Process{Pid: 99999999}
	if err := dead.Cancel(); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("Cancel on non-existent PID = %v, want os.ErrProcessDone", err)
	}

	failed := exec.CommandContext(t.Context(), writeScript(t, "failed", "exit 3\n"))
	Supervise(t.Context(), failed)
	if err := failed.Start(); err != nil {
		t.Fatal(err)
	}
	if err := WaitForExit(failed, func() {}); failed.ProcessState == nil || failed.ProcessState.ExitCode() != 3 || err == nil {
		t.Errorf("WaitForExit = %v, state = %v, want exit 3", err, failed.ProcessState)
	}

	running, stop := context.WithCancel(t.Context())
	defer stop()
	script := writeScript(t, "sleeper", "sleep 30\n")
	cmd := exec.CommandContext(running, script)
	Supervise(t.Context(), cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := WaitForExit(cmd, stop); err == nil {
		t.Error("expected non-nil error from WaitForExit when command was killed after grace period")
	}
}
