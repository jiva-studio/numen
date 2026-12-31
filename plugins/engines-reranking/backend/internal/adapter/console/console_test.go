package console

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestReportWritesTheFailureToStandardError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stderr")
	output, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	previous := os.Stderr
	os.Stderr = output
	Report("load model", errors.New("missing file"))
	os.Stderr = previous
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != "load model: missing file\n" {
		t.Errorf("stderr = %q, want the operation and its error", got)
	}
}
