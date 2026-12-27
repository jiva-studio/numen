package settings

import (
	"os"
	"path/filepath"
	"testing"
)

// Two processes opening a fresh installation both find no file. The one that
// writes second must read what the first wrote and not write the defaults over it.
// The test holds the lock the first writer holds, so OpenAt has found no file
// and waits on the lock while the other process writes.
func TestOpenAtKeepsTheFileAnotherProcessWroteFirst(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "numen.json")
	release, err := lockFile(path + lockSuffix)
	if err != nil {
		t.Fatal(err)
	}
	target := NewAppDeclaration().CreateDefaultFile()
	opened := make(chan error, 1)
	locking := make(chan struct{})
	files := NewFiles()
	files.lock = func(path string) (func() error, error) {
		close(locking)
		return lockFile(path)
	}
	go func() { opened <- files.OpenAt(path, &target) }()
	<-locking

	written := "{\"md.numen.sample\": {\"written\": \"first\"}}\n"
	if err := os.WriteFile(path, []byte(written), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	if err := <-opened; err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != written {
		t.Errorf("the file the other process wrote first was replaced with %d bytes of defaults", len(raw))
	}
	if got := target.Plugins["md.numen.sample"]["written"]; got != "first" {
		t.Errorf("OpenAt read %v from the file the other process wrote, want \"first\"", got)
	}
}
