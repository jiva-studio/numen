package textfile_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/textfile"
)

func TestWriteTextReplacesTheFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "account.json")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := (textfile.Writer{}).WriteText(t.Context(), path, `{"a":1}`); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != `{"a":1}` {
		t.Errorf("the file holds %q, %v", got, err)
	}
	if runtime.GOOS == "windows" {
		return
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("the mode is %v, %v", info.Mode(), err)
	}
}

func TestWriteTextFailsInAMissingFolder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gone", "account.json")
	if err := (textfile.Writer{}).WriteText(t.Context(), path, "x"); err == nil {
		t.Error("a file was written")
	}
}
