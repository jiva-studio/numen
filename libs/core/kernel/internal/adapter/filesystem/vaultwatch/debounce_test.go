package vaultwatch

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultreader"
	"github.com/rjeczalik/notify"
)

// event is one change, as delivered by the operating system.
type event struct{ path string }

func (e event) Event() notify.Event { return notify.Write }
func (e event) Path() string        { return e.path }
func (e event) Sys() any            { return nil }

func makeVaultOfNotes(t *testing.T, notes int) (root string, reader *vaultreader.VaultReader) {
	t.Helper()
	pos := t.TempDir()
	for i := range notes {
		name := filepath.Join(pos, fmt.Sprintf("Note%d.md", i))
		if err := os.WriteFile(name, []byte("# Note\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reader, err := vaultreader.Open(pos, vaultconfig.Options{})
	if err != nil {
		t.Fatal(err)
	}
	return reader.Root(), reader
}

func shapeOf(t *testing.T, reader *vaultreader.VaultReader) *vaultreader.Folders {
	t.Helper()
	shape, err := vaultreader.ReadShape(reader)
	if err != nil {
		t.Fatal(err)
	}
	return shape
}

func feed(t *testing.T, raw chan notify.EventInfo, root string, from, notes int) {
	t.Helper()
	for i := from; i < from+notes; i++ {
		raw <- event{path: filepath.Join(root, fmt.Sprintf("Note%d.md", i))}
	}
}

func waitForQueue(t *testing.T, q *queue, is func() bool) {
	t.Helper()
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(5 * time.Second)
	for {
		q.mu.Lock()
		isDone := is()
		q.mu.Unlock()
		if isDone {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the burst never reached the queue")
		}
	}
}

// TestABurstPastTheBacklogMeansTheVaultIsReadAgain. The burst is over before
// the debouncing looks at anything, so the answer does not depend on how fast the
// next event arrives — or on whether one arrives at all.
func TestABurstPastTheBacklogMeansTheVaultIsReadAgain(t *testing.T) {
	root, reader := makeVaultOfNotes(t, 5)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	// One event past the bound, and everything held goes with it.
	raw := make(chan notify.EventInfo, 4)
	queue := newQueue(4)
	go forwardEvents(ctx, raw, queue)
	feed(t, raw, root, 0, 5)
	waitForQueue(t, queue, func() bool { return queue.isOver })

	changes := make(chan []string)
	missing := make(chan struct{}, 1)
	go debounce(ctx, shapeOf(t, reader), vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

	select {
	case <-missing:
	case paths := <-changes:
		t.Fatalf("reported %v — what a burst past the backlog dropped cannot be named", paths)
	case <-time.After(5 * time.Second):
		t.Fatal("a burst past the backlog was not reported as lost")
	}
}

// TestABurstInsideTheBacklogIsNotALoss. Nothing was dropped, so no state is unknown,
// and a walk of the whole vault would be unnecessary work.
func TestABurstInsideTheBacklogIsNotALoss(t *testing.T) {
	root, reader := makeVaultOfNotes(t, 4)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	raw := make(chan notify.EventInfo, 4)
	queue := newQueue(4)
	go forwardEvents(ctx, raw, queue)
	feed(t, raw, root, 0, 4)
	waitForQueue(t, queue, func() bool { return len(queue.events) == 4 })

	changes := make(chan []string)
	missing := make(chan struct{}, 1)
	go debounce(ctx, shapeOf(t, reader), vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

	select {
	case <-missing:
		t.Fatal("a backlog that was never past its bound was read again")
	case paths := <-changes:
		slices.Sort(paths)
		want := []string{"Note0.md", "Note1.md", "Note2.md", "Note3.md"}
		if !slices.Equal(paths, want) {
			t.Fatalf("reported %v, want %v", paths, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a burst inside the backlog was never reported")
	}
}

// TestAListenerThatDoesNotTakeDoesNotStopTheReading. A listener takes as long as a
// reindex takes, and the operating system does not wait. Events that arrive while a
// batch is undelivered are read, debounced and reported after it.
func TestAListenerThatDoesNotAcceptDoesNotStopTheReading(t *testing.T) {
	// The clock of the bubble moves only once every goroutine of it waits, so the held batch is out before more arrive.
	synctest.Test(t, func(t *testing.T) {
		root, reader := makeVaultOfNotes(t, 9)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()

		raw := make(chan notify.EventInfo, 4)
		queue := newQueue(64)
		go forwardEvents(ctx, raw, queue)

		changes := make(chan []string)
		missing := make(chan struct{}, 1)
		go debounce(ctx, shapeOf(t, reader), vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

		// One note, debounced and held, leaves the goroutine with a batch that no listener
		// takes.
		feed(t, raw, root, 0, 1)
		time.Sleep(200 * time.Millisecond)

		// Eight more, through a channel with capacity four, while that batch is still
		// undelivered.
		feed(t, raw, root, 1, 8)

		deadline := time.After(5 * time.Second)
		for {
			select {
			case <-missing:
				t.Fatal("nothing was dropped and the whole vault was read again")
			case paths := <-changes:
				if slices.Contains(paths, "Note8.md") {
					return
				}
			case <-deadline:
				t.Fatal("what arrived behind an undelivered batch was never reported")
			}
		}
	})
}

// TestAFileAddedWhileAFolderIsPlacedIsReported. A file written before the watch on a new
// folder is in place raises no event. The folder is read only after the watch call
// returns, and the stand-in for that call writes the file, so only a read made after
// it finds the file.
func TestAFileAddedWhileAFolderIsPlacedIsReported(t *testing.T) {
	root, reader := makeVaultOfNotes(t, 1)
	ctx, stop := context.WithCancel(t.Context())
	defer stop()

	shape := shapeOf(t, reader)
	folder := filepath.Join(root, "later")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	shape.SetBeforeRead(func(dir string) error {
		if dir != folder {
			return nil
		}
		return os.WriteFile(filepath.Join(dir, "Added.md"), []byte("# Added\n"), 0o644)
	})

	raw := make(chan notify.EventInfo, 4)
	queue := newQueue(64)
	go forwardEvents(ctx, raw, queue)

	changes := make(chan []string)
	missing := make(chan struct{}, 1)
	go debounce(ctx, shape, vaultconfig.Options{DebounceDelay: 10 * time.Millisecond}, queue, changes, missing)

	raw <- event{path: folder}

	deadline := time.After(10 * time.Second)
	for {
		select {
		case paths := <-changes:
			if slices.Contains(paths, "later/Added.md") {
				return
			}
		case <-deadline:
			t.Fatal("a file written while the folder was placed was never reported")
		}
	}
}

// TestOneSaveIsOneReport. Several events arrive for a save, and the same path
// arrives from several of them; what comes out is one batch with one path in
// it, and nothing behind it.
func TestOneSaveIsOneReport(t *testing.T) {
	// The clock of the bubble moves only once every goroutine of it waits, so the events of the save are inside
	// the hold on a machine of any load.
	synctest.Test(t, func(t *testing.T) {
		root, reader := makeVaultOfNotes(t, 1)
		ctx, stop := context.WithCancel(t.Context())
		defer stop()

		raw := make(chan notify.EventInfo, 4)
		queue := newQueue(64)
		go forwardEvents(ctx, raw, queue)

		changes := make(chan []string)
		missing := make(chan struct{}, 1)
		go debounce(ctx, shapeOf(t, reader), vaultconfig.Options{DebounceDelay: 200 * time.Millisecond}, queue, changes, missing)

		// The clock of the bubble stops when the test returns, so the test waits for the last event.
		var saving sync.WaitGroup
		saving.Go(func() {
			for range 5 {
				feed(t, raw, root, 0, 1)
				time.Sleep(20 * time.Millisecond)
			}
		})
		defer saving.Wait()

		select {
		case paths := <-changes:
			if !slices.Equal(paths, []string{"Note0.md"}) {
				t.Fatalf("reported %v", paths)
			}
		case <-missing:
			t.Fatal("nothing was dropped and the whole vault was read again")
		case <-time.After(5 * time.Second):
			t.Fatal("nothing was reported")
		}

		select {
		case again := <-changes:
			t.Errorf("a second batch followed: %v", again)
		case <-missing:
			t.Error("nothing was dropped and the whole vault was read again")
		case <-time.After(5 * time.Second):
		}
	})
}
