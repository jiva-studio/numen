package watchhub

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rjeczalik/notify"
)

// waitForFolder returns once a folder is reported as made or moved in at path, past the events of
// whatever had that path before.
func waitForFolder(t *testing.T, c chan notify.EventInfo, path string) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case got := <-c:
			if got.Path() == path && got.Event() == notify.Create {
				return
			}
		case <-deadline:
			t.Fatalf("heard nothing of %s", path)
		}
	}
}

func writeNote(t *testing.T, c chan notify.EventInfo, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	waitForPath(t, c, path)
}

func renameFolder(t *testing.T, c chan notify.EventInfo, from, to string) {
	t.Helper()
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	waitForFolder(t, c, to)
}

func followRoot(t *testing.T) (root string, c chan notify.EventInfo) {
	t.Helper()
	root = makeTree(t)[""]
	c = make(chan notify.EventInfo, 256)
	stop, err := NewHub().Watch(root, true, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(stop)
	return root, c
}

func makeFolder(t *testing.T, c chan notify.EventInfo, dir string) {
	t.Helper()
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	waitForFolder(t, c, dir)
}

func TestAFolderMadeAgainUnderTheSameNameIsWatched(t *testing.T) {
	root, c := followRoot(t)
	rivers := filepath.Join(root, "rivers")
	makeFolder(t, c, rivers)
	writeNote(t, c, filepath.Join(rivers, "Volga.md"))
	if err := os.RemoveAll(rivers); err != nil {
		t.Fatal(err)
	}

	makeFolder(t, c, rivers)

	writeNote(t, c, filepath.Join(rivers, "Don.md"))
}

func TestARenamedFolderIsReportedUnderItsNewName(t *testing.T) {
	root, c := followRoot(t)
	rivers, streams := filepath.Join(root, "rivers"), filepath.Join(root, "streams")
	makeFolder(t, c, rivers)
	makeFolder(t, c, filepath.Join(rivers, "deltas"))

	renameFolder(t, c, rivers, streams)
	writeNote(t, c, filepath.Join(streams, "deltas", "Lena.md"))
	renameFolder(t, c, streams, rivers)

	writeNote(t, c, filepath.Join(rivers, "deltas", "Ob.md"))
}
