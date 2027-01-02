package derivedfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

// The rollback of an append truncates only what that append wrote. A second
// writer landing between opening the file and the write moves where this
// writer's bytes begin, so the original file length is not the rollback point.
func TestAnAppendIsTakenBackToWhereItLanded(t *testing.T) {
	dir := t.TempDir()
	pos := filepath.Join(dir, "run.txt")
	if err := os.WriteFile(pos, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, root)

	file, err := root.OpenFile("run.txt", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	other, err := os.OpenFile(pos, os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		testsupport.Close(t, file)
		t.Fatal(err)
	}
	if _, err := other.Write([]byte("two\n")); err != nil {
		t.Fatal(err)
	}
	if err := other.Close(); err != nil {
		t.Fatal(err)
	}

	wrote, err := file.Write([]byte("three\n"))
	if err != nil {
		t.Fatal(err)
	}
	if err := closeAndTruncate(root, file, "run.txt", wrote); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(pos)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "one\ntwo\n" {
		t.Errorf("the file holds %q, want both lines that landed whole", got)
	}
}

// A write that landed nothing has nothing to take back.
func TestAnAppendThatLandedNothingSplitsNothing(t *testing.T) {
	dir := t.TempDir()
	pos := filepath.Join(dir, "run.txt")
	if err := os.WriteFile(pos, []byte("one\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, root)
	file, err := root.OpenFile("run.txt", os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := closeAndTruncate(root, file, "run.txt", 0); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(pos); err != nil || string(got) != "one\n" {
		t.Errorf("the file holds %q, want what stood there: %v", got, err)
	}
}

func TestAShortAppendWithoutAnErrorIsAShortWrite(t *testing.T) {
	err := newShortAppendError("x", 2, 5, nil)

	if !errors.Is(err, io.ErrShortWrite) || !strings.Contains(err.Error(), "2 of 5") {
		t.Errorf("error = %v, want a short write of 2 of 5", err)
	}
}

func TestRollingBackAnAppendReportsFileFailures(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, root)
	if err := truncateFile(root, "missing", 0); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("truncating a missing file = %v", err)
	}
	file, err := root.OpenFile("run.txt", os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	for _, count := range []int{0, 1} {
		if err := closeAndTruncate(root, file, "run.txt", count); !errors.Is(err, os.ErrClosed) {
			t.Errorf("rolling back %d bytes on a closed file = %v", count, err)
		}
	}
	if err := truncateFile(root, "run.txt", -1); err == nil {
		t.Error("truncation to a negative size succeeded")
	}
}
