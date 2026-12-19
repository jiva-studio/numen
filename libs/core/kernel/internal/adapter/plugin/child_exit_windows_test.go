package plugin_test

import (
	"os"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
)

func waitForExit(t *testing.T, proc *os.Process) {
	t.Helper()
	// The folder of the plugin is removed next, and Windows refuses to delete the executable of a process that
	// has not ended yet, even once its listener is closed.
	if _, err := proc.Wait(); err != nil && !wiretest.HasExited(err) {
		t.Errorf("wait for the child process %d: %v", proc.Pid, err)
	}
}
