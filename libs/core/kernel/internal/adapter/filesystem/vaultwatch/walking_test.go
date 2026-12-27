package vaultwatch

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/rjeczalik/notify"
)

func makeVaultAndShape(t *testing.T) (string, *vaultreader.Folders) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Note.md"), []byte("# Note\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	reader, err := vaultreader.Open(root, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	shape, err := vaultreader.ReadShape(reader)
	if err != nil {
		t.Fatal(err)
	}
	return root, shape
}

func writeFolderOfNotes(t *testing.T, root, name string, notes int) string {
	t.Helper()
	pos := filepath.Join(root, name)
	if err := os.MkdirAll(pos, 0o755); err != nil {
		t.Fatal(err)
	}
	for i := range notes {
		one := filepath.Join(pos, "Note"+string(rune('a'+i%26))+string(rune('a'+i/26))+".md")
		if err := os.WriteFile(one, []byte("# One\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return pos
}

// TestAFolderThatArrivesIsReportedThroughTheDebounce. The walk runs alongside
// the debounce, so what it finds has to be reported back through it.
func TestAFolderThatArrivesIsReportedThroughTheDebounce(t *testing.T) {
	root, shape := makeVaultAndShape(t)
	pos := writeFolderOfNotes(t, root, "library", 2)

	raw := make(chan notify.EventInfo, 4)
	changes := make(chan []string)
	missing := make(chan struct{}, 1)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	queue := newQueue(64)
	go forwardEvents(ctx, raw, queue)
	go debounce(ctx, shape, vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

	raw <- event{path: pos}

	select {
	case change := <-changes:
		slices.Sort(change)
		if len(change) != 2 {
			t.Fatalf("the folder that arrived was reported as %v", change)
		}
	case <-missing:
		t.Fatal("a folder of two notes was answered as the whole vault")
	case <-time.After(10 * time.Second):
		t.Fatal("the folder that arrived was never reported")
	}
}

// TestAFolderWithNoFileIsAChange. A folder holding no file, or only folders,
// adds no source, yet it is drawn in the tree, so the vault is read again.
func TestAFolderWithNoFileIsAChange(t *testing.T) {
	for name, build := range map[string]func(string) string{
		"empty folder": func(root string) string {
			pos := filepath.Join(root, "Saltworks")
			if err := os.Mkdir(pos, 0o755); err != nil {
				t.Fatal(err)
			}
			return pos
		},
		"folder holding an empty folder": func(root string) string {
			pos := filepath.Join(root, "Saltworks")
			if err := os.MkdirAll(filepath.Join(pos, "Brine tanks"), 0o755); err != nil {
				t.Fatal(err)
			}
			return pos
		},
	} {
		t.Run(name, func(t *testing.T) {
			root, shape := makeVaultAndShape(t)
			pos := build(root)

			raw := make(chan notify.EventInfo, 4)
			changes := make(chan []string, 1)
			missing := make(chan struct{}, 1)
			ctx, stop := context.WithCancel(t.Context())
			defer stop()
			queue := newQueue(64)
			go forwardEvents(ctx, raw, queue)
			go debounce(ctx, shape, vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

			raw <- event{path: pos}

			select {
			case <-missing:
			case change := <-changes:
				t.Fatalf("the folder was reported as the sources %v", change)
			case <-time.After(10 * time.Second):
				t.Fatal("the folder that arrived was never reported")
			}
		})
	}
}

// TestDebounce_PlacesQueuedFolderAfterEmptyFolder. An empty folder asks for the vault to be read
// again, which finds the files of every folder and places the watch on none.
func TestDebounce_PlacesQueuedFolderAfterEmptyFolder(t *testing.T) {
	root, shape := makeVaultAndShape(t)
	empty := filepath.Join(root, "empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	waiting := writeFolderOfNotes(t, root, "library", 1)

	proceed := make(chan struct{})
	placed := make(chan struct{})
	shape.SetBeforeRead(func(dir string) error {
		switch dir {
		case empty:
			<-proceed
		case waiting:
			close(placed)
		}
		return nil
	})

	raw := make(chan notify.EventInfo, 4)
	changes := make(chan []string)
	missing := make(chan struct{}, 1)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	queue := newQueue(64)
	go forwardEvents(ctx, raw, queue)
	go debounce(ctx, shape, vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

	raw <- event{path: empty}
	raw <- event{path: waiting}
	waitForQueue(t, queue, func() bool { return shape.IsKnownFolder("library") })
	close(proceed)

	select {
	case <-missing:
	case <-time.After(5 * time.Second):
		t.Fatal("the empty folder did not ask for the vault to be read again")
	}
	select {
	case <-placed:
	case <-time.After(5 * time.Second):
		t.Fatal("the folder that waited behind the empty one was never placed")
	}
}
