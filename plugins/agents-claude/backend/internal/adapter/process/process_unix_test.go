//go:build unix

package process

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSuperviseAndWaitForExitKillProcessGroup(t *testing.T) {
	empty := &exec.Cmd{}
	Supervise(t.Context(), empty)
	if empty.WaitDelay != 2*time.Second || ExitGrace != time.Second {
		t.Fatalf("WaitDelay = %v, ExitGrace = %v", empty.WaitDelay, ExitGrace)
	}
	if empty.SysProcAttr == nil || !empty.SysProcAttr.Setpgid {
		t.Fatalf("SysProcAttr = %+v, want Setpgid=true", empty.SysProcAttr)
	}
	if err := empty.Cancel(); err != nil {
		t.Errorf("Cancel on unstarted command = %v, want nil", err)
	}

	pidFile := filepath.Join(t.TempDir(), "child.pid")
	script := writeScript(t, "hang", "sleep 30 &\necho $! > "+pidFile+"\nwait\n")
	cmd := exec.CommandContext(t.Context(), script)
	Supervise(t.Context(), cmd)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var rawPID []byte
	waitUntil(t, func() bool {
		data, err := os.ReadFile(pidFile)
		rawPID = data
		return err == nil && strings.TrimSpace(string(data)) != ""
	})
	childPID, err := strconv.Atoi(strings.TrimSpace(string(rawPID)))
	if err != nil {
		t.Fatalf("read child pid %q: %v", rawPID, err)
	}

	var stopErr error
	waitErr := WaitForExit(cmd, func() { stopErr = cmd.Cancel() })
	if waitErr == nil {
		t.Error("expected killed command to return non-nil Wait error")
	}
	if stopErr != nil {
		t.Errorf("first Cancel = %v, want nil", stopErr)
	}
	// A killed child stays a zombie until its new parent reaps it, and a zombie still answers signal 0.
	waitUntil(t, func() bool { return errors.Is(cmd.Cancel(), os.ErrProcessDone) })
	waitUntil(t, func() bool { return !isRunning(t, childPID) })
}

func isRunning(t *testing.T, pid int) bool {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	if exitErr := (*exec.ExitError)(nil); errors.As(err, &exitErr) {
		return false
	} else if err != nil {
		t.Fatal(err)
	}
	state := strings.TrimSpace(string(out))
	return state != "" && !strings.HasPrefix(state, "Z")
}

func waitUntil(t *testing.T, isDone func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !isDone() {
		select {
		case <-deadline:
			t.Fatal("the condition did not hold within 5s")
		case <-time.After(5 * time.Millisecond):
		}
	}
}
