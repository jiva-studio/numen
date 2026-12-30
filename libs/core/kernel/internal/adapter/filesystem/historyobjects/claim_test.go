package historyobjects_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/historyobjects"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const historyClaimFolder = "NUMEN_TEST_HISTORY_CLAIM_FOLDER"

func TestHistoryContentClaimSpansProcesses(t *testing.T) {
	dir := t.TempDir()
	objects := historyobjects.New(dir, testsupport.NewClock())
	err := objects.RunLocked(t.Context(), func() error {
		child := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestClaimHistoryContentInSecondProcess$", "-test.timeout=1m")
		child.Env = append(os.Environ(), historyClaimFolder+"="+dir)
		output, err := child.CombinedOutput()
		if err != nil {
			return fmt.Errorf("claim the history from another process: %s: %w", output, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

type cancelOnWait struct {
	*testsupport.ManualClock
	cancel context.CancelFunc
}

func (c cancelOnWait) Wait(ctx context.Context, _ time.Duration) error {
	c.cancel()
	return ctx.Err()
}

func TestClaimHistoryContentInSecondProcess(t *testing.T) {
	dir := os.Getenv(historyClaimFolder)
	if dir == "" {
		t.Skip("run by TestHistoryContentClaimSpansProcesses")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	objects := historyobjects.New(dir, cancelOnWait{ManualClock: testsupport.NewClock(), cancel: cancel})
	err := objects.RunLocked(ctx, func() error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("claim while the parent holds the folder: %v, want cancellation while waiting", err)
	}
}
