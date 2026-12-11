package desktophost

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"testing"
)

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestRecordCrashes_CreatesCrashFileInLogsDir(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		if err := debug.SetCrashOutput(nil, debug.CrashOptions{}); err != nil {
			t.Error(err)
		}
	})

	var out bytes.Buffer
	RecordCrashes(filepath.Join(dir, "index.db"), "numen-flashcards", &out)

	if out.Len() != 0 {
		t.Fatalf("unexpected output: %q", out.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "logs", "crash.txt")); err != nil {
		t.Fatalf("crash file was not created: %v", err)
	}
}

func TestRecordCrashes_ReportsFailureWithAppName(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "logs")
	if err := os.WriteFile(blocker, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	RecordCrashes(filepath.Join(dir, "index.db"), "numen-flashcards", &out)

	if !strings.HasPrefix(out.String(), "numen-flashcards: ") {
		t.Fatalf("output = %q, want prefix %q", out.String(), "numen-flashcards: ")
	}
}

func TestRecordCrashes_IgnoresWriteFailure(t *testing.T) {
	dir := t.TempDir()
	blocker := filepath.Join(dir, "logs")
	if err := os.WriteFile(blocker, []byte("not a dir"), 0o600); err != nil {
		t.Fatal(err)
	}

	RecordCrashes(filepath.Join(dir, "index.db"), "numen-flashcards", failingWriter{})
}
