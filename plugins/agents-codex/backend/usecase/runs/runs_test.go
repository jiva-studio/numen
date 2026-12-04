package runs

import (
	"errors"
	"os"
	"testing"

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

	// Close reports an error when os.RemoveAll fails (e.g. "." cannot be removed).
	r2 := New(newFolders())
	r2.dir = "."
	if err := r2.Close(); err == nil {
		t.Error("Close with dir='.' succeeded, want error")
	}

	// GetDir reports an error when TMPDIR does not exist.
	r3 := New(newFolders())
	for _, env := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(env, "/dev/null/nonexistent")
	}
	if _, err := r3.GetDir(); err == nil {
		t.Error("GetDir with invalid TMPDIR succeeded, want error")
	}
}
