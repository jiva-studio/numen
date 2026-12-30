package permissionfile_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/permission"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/internal/adapter/permissionfile"
)

var errNoFolder = errors.New("the host granted no directory")

func openFile(dir string) permissionfile.File {
	return permissionfile.New(func() (string, error) { return dir, nil })
}

func TestReadReturnsTheLastDecision(t *testing.T) {
	dir := t.TempDir()
	if state := openFile(dir).Read(); state != permission.Undecided {
		t.Errorf("before the first write the file read %q", state)
	}
	for _, want := range []permission.State{permission.Allowed, permission.Off} {
		if err := openFile(dir).Write(want); err != nil {
			t.Fatal(err)
		}
		if state := openFile(dir).Read(); state != want {
			t.Errorf("the file read %q after %q", state, want)
		}
	}
}

func TestADamagedFileIsNoDecision(t *testing.T) {
	for _, content := range []string{"", "{", `{"state":"yes"}`, `{}`} {
		dir := t.TempDir()
		if err := openFile(dir).Write(permission.Allowed); err != nil {
			t.Fatal(err)
		}
		kept, err := filepath.Glob(filepath.Join(dir, "*"))
		if err != nil || len(kept) != 1 {
			t.Fatalf("the folder holds %v, %v, want the one file", kept, err)
		}
		if err := os.WriteFile(kept[0], []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if state := openFile(dir).Read(); state != permission.Undecided {
			t.Errorf("the file %q read %q, want no decision", content, state)
		}
	}
}

func TestADecisionIsNotStoredWithoutADataFolder(t *testing.T) {
	file := permissionfile.New(func() (string, error) { return "", errNoFolder })

	if err := file.Write(permission.Allowed); !errors.Is(err, errNoFolder) {
		t.Errorf("Write answered %v, want %v", err, errNoFolder)
	}
	if err := openFile("").Write(permission.Allowed); err == nil {
		t.Error("Write into no folder succeeded")
	}
	if state := file.Read(); state != permission.Undecided {
		t.Errorf("Read returned %q without a folder", state)
	}
}
