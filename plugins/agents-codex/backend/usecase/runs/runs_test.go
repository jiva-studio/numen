package runs

import (
	"context"
	"errors"
	"os"
	"testing"
	"testing/synctest"

	"github.com/jiva-studio/numen/plugins/agents-codex/backend/internal/adapter/tempdir"
)

func newFolders() tempdir.Folders { return tempdir.Folders{Pattern: "numen-codex-tasks-*"} }

func TestBeginCloseAndDirLifecycle(t *testing.T) {
	r := New(newFolders())
	if r.nextRun != 0 {
		t.Fatalf("New: nextRun = %d", r.nextRun)
	}

	ctx1, end1, err := r.Begin(t.Context())
	if err != nil || r.nextRun != 1 || len(r.cancels) != 1 {
		t.Fatalf("Begin 1: err=%v nextRun=%d cancels=%d", err, r.nextRun, len(r.cancels))
	}
	end1()
	if ctx1.Err() == nil || len(r.cancels) != 0 {
		t.Errorf("after end1: ctxErr=%v cancels=%d", ctx1.Err(), len(r.cancels))
	}

	// GetDir creates and reuses one temp directory, and Close removes it.
	dir1, err := r.GetDir()
	if err != nil || dir1 == "" {
		t.Fatalf("GetDir 1 = %q, %v", dir1, err)
	}
	dir2, err := r.GetDir()
	if err != nil || dir2 != dir1 {
		t.Fatalf("GetDir 2 = %q, %v, want %q", dir2, err, dir1)
	}

	// Start two concurrent runs and verify Close cancels both and waits for them.
	runA, endA, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	runB, endB, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		<-runA.Done()
		endA()
	}()
	go func() {
		<-runB.Done()
		endB()
	}()

	cleanSentinel := errors.New("clean failed")
	r.KeepError(nil)
	if r.cleanErrs != nil {
		t.Errorf("keeping a nil error produced %v", r.cleanErrs)
	}
	r.KeepError(cleanSentinel)
	if err := r.Close(); !errors.Is(err, cleanSentinel) {
		t.Errorf("first Close = %v, want %v", err, cleanSentinel)
	}
	if _, err := os.Stat(dir1); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("dir %q still exists after Close: %v", dir1, err)
	}
	// Second Close returns nil immediately.
	if err := r.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
	if _, _, err := r.Begin(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("Begin after Close = %v, want ErrClosed", err)
	}
}

type failingFolders struct {
	createErr error
	removeErr error
}

func (f failingFolders) Create() (string, error) { return "work", f.createErr }
func (f failingFolders) Remove(string) error     { return f.removeErr }

func TestFolderFailuresPreserveTheirCauses(t *testing.T) {
	createErr := errors.New("cannot create folder")
	r := New(failingFolders{createErr: createErr})
	if dir, err := r.GetDir(); dir != "" || !errors.Is(err, createErr) {
		t.Errorf("GetDir = %q, %v, want the creation error", dir, err)
	}
	removeErr := errors.New("cannot remove folder")
	r = New(failingFolders{removeErr: removeErr})
	if _, err := r.GetDir(); err != nil {
		t.Fatal(err)
	}
	toolErr := errors.New("cannot stop tools")
	r.KeepError(toolErr)
	if err := r.Close(); !errors.Is(err, removeErr) || !errors.Is(err, toolErr) {
		t.Errorf("Close = %v, want the removal and tool errors", err)
	}
}

func TestCloseWaitsForTheRunAndReportsItsFailureWithoutAFolder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := New(newFolders())
		ctx, end, err := r.Begin(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		closed := make(chan error, 1)
		go func() { closed <- r.Close() }()
		synctest.Wait()
		if !errors.Is(ctx.Err(), context.Canceled) || len(closed) != 0 {
			t.Errorf("context = %v, completed closes = %d, want cancellation and a pending close", ctx.Err(), len(closed))
		}
		failure := errors.New("cannot stop tools")
		r.KeepError(failure)
		end()
		if err := <-closed; !errors.Is(err, failure) {
			t.Errorf("Close = %v, want the run's failure", err)
		}
	})
}
