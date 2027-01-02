package historyobjects_test

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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

type claimTimer struct {
	*testsupport.ManualClock
	wait func(time.Duration) error
}

func (c claimTimer) Wait(_ context.Context, delay time.Duration) error {
	return c.wait(delay)
}

func TestClaimHistoryContentInSecondProcess(t *testing.T) {
	dir := os.Getenv(historyClaimFolder)
	if dir == "" {
		t.Skip("run by TestHistoryContentClaimSpansProcesses")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	objects := historyobjects.New(dir, claimTimer{ManualClock: testsupport.NewClock(), wait: func(time.Duration) error {
		cancel()
		return ctx.Err()
	}})
	err := objects.RunLocked(ctx, func() error { return nil })
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("claim while the parent holds the folder: %v, want cancellation while waiting", err)
	}
}

func TestClaimCancellationBeforeOpeningFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	objects := historyobjects.New(dir, testsupport.NewClock())
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := objects.RunLocked(ctx, func() error { return nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("claim = %v, want cancellation", err)
	}
	if _, err := os.Stat(dir); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("folder after cancellation = %v, want missing", err)
	}
}

func TestClaimRetriesRespectCancellationAndTimerErrors(t *testing.T) {
	failure := errors.New("timer failed")
	for _, want := range []error{failure, context.Canceled} {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		waitCount := 0
		timer := claimTimer{ManualClock: testsupport.NewClock(), wait: func(delay time.Duration) error {
			waitCount++
			if waitCount != 1 || delay != 10*time.Millisecond {
				t.Fatalf("wait %d = %s, want one 10ms wait", waitCount, delay)
			}
			if errors.Is(want, context.Canceled) {
				cancel()
				return nil
			}
			return failure
		}}
		objects := historyobjects.New(t.TempDir(), timer)
		err := objects.RunLocked(t.Context(), func() error {
			return objects.RunLocked(ctx, func() error {
				t.Fatal("the second claim entered the critical section")
				return nil
			})
		})
		if !errors.Is(err, want) || waitCount != 1 {
			t.Errorf("claim = %v after %d waits, want %v after one", err, waitCount, want)
		}
	}
}

func TestClaimReleasesAfterCallbackFailure(t *testing.T) {
	failure := errors.New("callback failed")
	timer := claimTimer{ManualClock: testsupport.NewClock(), wait: func(time.Duration) error {
		t.Fatal("the previous claim still blocks the folder")
		return nil
	}}
	objects := historyobjects.New(t.TempDir(), timer)
	if err := objects.RunLocked(t.Context(), func() error { return failure }); !errors.Is(err, failure) {
		t.Errorf("claim = %v, want %v", err, failure)
	}
	if err := objects.RunLocked(t.Context(), func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestClaimPropagatesOpenFailureWithoutRetry(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "objects.claim")
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	timer := claimTimer{ManualClock: testsupport.NewClock(), wait: func(time.Duration) error {
		t.Fatal("retried a filesystem error")
		return nil
	}}
	objects := historyobjects.New(dir, timer)
	err := objects.RunLocked(t.Context(), func() error { return nil })
	if cause, ok := errors.AsType[*fs.PathError](err); !ok || cause.Path != path {
		t.Errorf("claim = %v, want a filesystem error for %s", err, path)
	}
}
