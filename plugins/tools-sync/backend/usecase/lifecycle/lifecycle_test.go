package lifecycle_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/hosttest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/restoretest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/finalpass"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/lifecycle"
)

const interval = 30 * time.Second

func newLifecycle(w *synctest.PhoneWorld, s *synctest.Stream) *lifecycle.Lifecycle {
	return lifecycle.NewLifecycle(w.Phone.GetLifecycleDeps(interval, hintLoop{stream: s, pass: w.Phone.NewSyncVault()}, w.Phone.NewWakes()))
}

func TestResume_RunsAPassAtOnceAndOpensTheStream(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	w.Computer.WriteNote(synctest.ComputerVault, "Shopping list.md", "milk")
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)
	resume := newLifecycle(w, s)

	if err := resume.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := resume.Suspend(t.Context()); err != nil {
			t.Error(err)
		}
	})

	synctest.WaitUntil(t, "the note on the phone", func() bool {
		text, ok := w.Phone.ReadNote(synctest.PhoneVault, "Shopping list.md")
		return ok && text == "milk"
	})
	synctest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() == 1 })
}

func TestResume_IsIdempotent(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	life := newLifecycle(w, s)
	for range 2 {
		if err := life.Resume(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		if err := life.Suspend(t.Context()); err != nil {
			t.Error(err)
		}
	})

	synctest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() >= 1 })
	if got := s.CountOpened(); got != 1 {
		t.Errorf("%d streams were opened by two calls, want 1", got)
	}
}

func TestSuspend_ClosesTheStreamAndAsksForNothingMore(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	life := newLifecycle(w, s)
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	synctest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() == 1 })

	if err := life.Suspend(t.Context()); err != nil {
		t.Fatal(err)
	}

	if open := s.CountOpen(); open != 0 {
		t.Errorf("%d streams are open after Suspend, want 0", open)
	}
	asked := w.Server.CountRequests()
	w.Clock.Advance(2 * interval)
	if got := w.Server.CountRequests(); got != asked {
		t.Errorf("the server took %d requests after Suspend, want none in two intervals", got-asked)
	}
}

func TestSuspend_IsIdempotent(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	life := newLifecycle(w, &synctest.Stream{})
	for range 2 {
		if err := life.Suspend(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestResume_OpensTheStreamAgainAfterSuspend(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	life := newLifecycle(w, s)
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := life.Suspend(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := life.Suspend(t.Context()); err != nil {
			t.Error(err)
		}
	})

	synctest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() == 1 })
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

// newDiskPhone returns a computer of the account of a new world and a phone whose vault is a folder on the disk,
// connected to the synced vault of the computer. The files of the disk carry the time of the machine, so a note written
// on the phone settles only ten seconds after the phone first sees it, as on a real phone.
func newDiskPhone(t *testing.T) (*synctest.Clock, *synctest.Computer, *synctest.Computer) {
	t.Helper()
	clock := synctest.NewClock(synctest.GetStart())
	server := synctest.NewServer(t, clock)
	words := synctest.NewWords(t)
	computer := synctest.NewFirstComputer(t, server, clock, synctest.ComputerVault, words)
	computer.Connect(t, synctest.ComputerVault)
	phone := synctest.NewComputer(t, server, clock, hosttest.CreateOnDisk(t, synctest.PhoneVault, nil))
	phone.Fake.StartRestore(words)
	if _, err := restoretest.Complete(t.Context(), phone.Client, phone.Fake, server.AccountURL, server.NewHTTP(), clock.Now); err != nil {
		t.Fatal(err)
	}
	if err := phone.SignIn(t.Context()); err != nil {
		t.Fatal(err)
	}
	phone.LazyHeavy = true
	phone.ConnectExisting(t, synctest.PhoneVault, computer.Link(t, synctest.ComputerVault).RemoteVaultID)
	return clock, computer, phone
}

func TestSuspend_SendsTheNoteWrittenOnThePhoneJustBeforeItLeaves(t *testing.T) {
	clock, computer, phone := newDiskPhone(t)
	life := lifecycle.NewLifecycle(phone.GetLifecycleDeps(interval, hintLoop{stream: &synctest.Stream{}, pass: phone.NewSyncVault()}, phone.NewWakes()))
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	phone.WriteNote(synctest.PhoneVault, "Shopping list.md", "bread")
	clock.Advance(time.Second)

	if err := life.Suspend(t.Context()); err != nil {
		t.Fatal(err)
	}

	if err := computer.Sync(t.Context(), synctest.ComputerVault); err != nil {
		t.Fatal(err)
	}
	if text, ok := computer.ReadNote(synctest.ComputerVault, "Shopping list.md"); !ok || text != "bread" {
		t.Errorf("note on the computer = %q (there: %v), want bread", text, ok)
	}
}

// slowPass is a pass that does not end until the context does: a connection that hangs.
type slowPass struct{ started chan struct{} }

func (p slowPass) Execute(ctx context.Context, _ domain.VaultID) error {
	select {
	case p.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return ctx.Err()
}

func TestSuspend_StopsAfterTheGraceWhenThePassDoesNotEnd(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	deps := w.Phone.GetLifecycleDeps(interval, hintLoop{stream: &synctest.Stream{}, pass: w.Phone.NewSyncVault()}, w.Phone.NewWakes())
	pass := slowPass{started: make(chan struct{}, 1)}
	deps.FinalPass = w.Phone.NewFinalPass(pass)
	life := lifecycle.NewLifecycle(deps)
	w.Phone.WriteNote(synctest.PhoneVault, "Shopping list.md", "bread")
	w.Clock.Advance(time.Minute)
	ended := make(chan error, 1)

	go func() { ended <- life.Suspend(t.Context()) }()
	<-pass.started
	if waited := w.Clock.AwaitWait(t); waited != finalpass.Grace {
		t.Fatalf("Suspend waits %v for the pass, want %v", waited, finalpass.Grace)
	}
	w.Clock.Advance(finalpass.Grace)

	if err := <-ended; err != nil {
		t.Errorf("Suspend returned %v after the grace, want it to stop without an error", err)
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

func TestClose_ClosesTheStreamWithoutAPassAndAsksForNothingMore(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	life := newLifecycle(w, s)
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	synctest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() == 1 })
	w.Computer.WriteNote(synctest.ComputerVault, "Shopping list.md", "milk")
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)
	asked := w.Server.CountRequests()

	if err := life.Close(); err != nil {
		t.Fatal(err)
	}

	if open := s.CountOpen(); open != 0 {
		t.Errorf("%d streams are open after Close, want 0", open)
	}
	w.Clock.Advance(2 * interval)
	if got := w.Server.CountRequests(); got != asked {
		t.Errorf("the server took %d requests after Close, want none", got-asked)
	}
}

func TestResume_StartsNothingAfterClose(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &synctest.Stream{}
	life := newLifecycle(w, s)
	if err := life.Close(); err != nil {
		t.Fatal(err)
	}

	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}

	if got := s.CountOpened(); got != 0 {
		t.Errorf("streams opened = %d, want nothing started after Close", got)
	}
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
