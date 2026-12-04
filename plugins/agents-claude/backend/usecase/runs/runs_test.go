package runs

import (
	"errors"
	"slices"
	"testing"
)

type spyTempDirs struct {
	dir       string
	createErr error
	removeErr error
	created   int
	removed   []string
}

func (d *spyTempDirs) Create() (string, error) {
	d.created++
	return d.dir, d.createErr
}

func (d *spyTempDirs) Remove(dir string) error {
	d.removed = append(d.removed, dir)
	return d.removeErr
}

func TestCloseCancelsARunningRunAndWaitsForIt(t *testing.T) {
	r := New(&spyTempDirs{dir: "/tmp/runs"})
	runCtx, end, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	isEnded := make(chan bool, 1)
	go func() {
		<-runCtx.Done()
		isEnded <- true
		end()
	}()
	if err := r.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	select {
	case <-isEnded:
	default:
		t.Fatal("Close returned before the run ended")
	}
	if _, _, err := r.Begin(t.Context()); !errors.Is(err, ErrClosed) {
		t.Errorf("Begin after Close = %v, want ErrClosed", err)
	}
	if err := r.Close(); err != nil {
		t.Errorf("second Close = %v, want nil", err)
	}
}

func TestEndedRunLeavesItsParentContext(t *testing.T) {
	r := New(&spyTempDirs{dir: "/tmp/runs"})
	runCtx, end, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	end()
	if runCtx.Err() == nil {
		t.Error("the context of an ended run is not canceled")
	}
	if t.Context().Err() != nil {
		t.Error("ending a run canceled its parent")
	}
	if err := r.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}

func TestGetDirCreatesTheFolderOnceAndCloseRemovesIt(t *testing.T) {
	dirs := &spyTempDirs{dir: "/tmp/runs"}
	r := New(dirs)
	for range 2 {
		if dir, err := r.GetDir(); err != nil || dir != "/tmp/runs" {
			t.Fatalf("GetDir = (%q, %v), want /tmp/runs", dir, err)
		}
	}
	if dirs.created != 1 {
		t.Errorf("the folder was created %d times, want 1", dirs.created)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dirs.removed, []string{"/tmp/runs"}) {
		t.Errorf("removed %v, want [/tmp/runs]", dirs.removed)
	}
}

func TestCloseWithoutAFolderRemovesNothing(t *testing.T) {
	dirs := &spyTempDirs{dir: "/tmp/runs"}
	if err := New(dirs).Close(); err != nil {
		t.Fatal(err)
	}
	if len(dirs.removed) != 0 {
		t.Errorf("removed %v, want nothing", dirs.removed)
	}
}

func TestGetDirReportsAFolderNotCreated(t *testing.T) {
	refused := errors.New("no space")
	r := New(&spyTempDirs{createErr: refused})
	if _, err := r.GetDir(); !errors.Is(err, refused) {
		t.Errorf("GetDir = %v, want the error of the folder", err)
	}
}

func TestCloseReturnsTheKeptFailuresAndTheFolderNotRemoved(t *testing.T) {
	notReleased := errors.New("the tools are still served")
	notRemoved := errors.New("folder busy")
	r := New(&spyTempDirs{dir: "/tmp/runs", removeErr: notRemoved})
	if _, err := r.GetDir(); err != nil {
		t.Fatal(err)
	}
	r.KeepError(nil)
	r.KeepError(notReleased)
	err := r.Close()
	if !errors.Is(err, notReleased) || !errors.Is(err, notRemoved) {
		t.Errorf("Close = %v, want the kept failure and the folder not removed", err)
	}
}

func TestCloseWithNothingKeptReturnsNil(t *testing.T) {
	r := New(&spyTempDirs{dir: "/tmp/runs"})
	r.KeepError(nil)
	_, end, err := r.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	end()
	if err := r.Close(); err != nil {
		t.Errorf("Close = %v, want nil", err)
	}
}
