package lifecycle_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/lifecycle"
)

const interval = 30 * time.Second

func newLifecycle(w *synctest.PhoneWorld, s *synctest.Stream) *lifecycle.Lifecycle {
	return lifecycle.NewLifecycle(w.Phone.GetLifecycleDeps(interval, hintLoop{stream: s, pass: w.Phone.NewSyncVault()}, w.Phone.NewWakes()))
}

func TestSuspend_SendsTheNoteCreatedOnThePhoneBeforeItStops(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	life := newLifecycle(w, &synctest.Stream{})
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	w.Phone.WriteNote(synctest.PhoneVault, "Shopping list.md", "bread")
	w.Clock.Advance(time.Minute)

	if err := life.Suspend(t.Context()); err != nil {
		t.Fatal(err)
	}

	w.SyncComputer(t)
	if text, ok := w.Computer.ReadNote(synctest.ComputerVault, "Shopping list.md"); !ok || text != "bread" {
		t.Errorf("note on the computer = %q (there: %v), want bread", text, ok)
	}
}

func TestResume_SendsTheNoteCreatedWhileTheApplicationWasClosed(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.Phone.WriteNote(synctest.PhoneVault, "Shopping list.md", "eggs")
	w.Clock.Advance(time.Minute)
	life := newLifecycle(w, &synctest.Stream{})
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := life.Suspend(t.Context()); err != nil {
			t.Error(err)
		}
	})

	synctest.WaitUntil(t, "the note on the computer", func() bool {
		w.SyncComputer(t)
		text, ok := w.Computer.ReadNote(synctest.ComputerVault, "Shopping list.md")
		return ok && text == "eggs"
	})
}

// hintLoop reads the stream of the test and passes over each vault a hint names.
type hintLoop struct {
	stream *synctest.Stream
	pass   interface {
		Execute(ctx context.Context, id domain.VaultID) error
	}
}

func (l hintLoop) Execute(ctx context.Context) error {
	var mu sync.Mutex
	var failed []error
	err := l.stream.Watch(ctx, func(id domain.VaultID) {
		if err := l.pass.Execute(ctx, id); err != nil {
			mu.Lock()
			failed = append(failed, err)
			mu.Unlock()
		}
	})
	mu.Lock()
	defer mu.Unlock()
	return errors.Join(append(failed, err)...)
}
