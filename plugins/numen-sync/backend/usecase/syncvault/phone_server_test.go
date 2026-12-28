package syncvault_test

import (
	"context"
	"errors"
	gosync "sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/stacktest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/testsupport/synctest"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/lifecycle"
)

// The tests of this file run the scenarios of features/mobile/sync on real pieces: a computer and a phone with
// their use cases over the real sync server, the test host of the SDK and a clock set by hand. The network
// stream is the one thing a test replaces with a fake.

const (
	guidePath = "Books/Guide.pdf"
	listPath  = "Shopping list.md"
)

func newLifecycle(w *synctest.PhoneWorld, s *stacktest.Stream) *lifecycle.Lifecycle {
	return lifecycle.NewLifecycle(w.Phone.GetLifecycleDeps(30*time.Second, hintLoop{stream: s, pass: w.Phone.NewSyncVault()}, w.Phone.NewWakes()))
}

func suspendAfter(t *testing.T, life *lifecycle.Lifecycle) {
	t.Helper()
	t.Cleanup(func() {
		if err := life.Suspend(t.Context()); err != nil {
			t.Error(err)
		}
	})
}

func hasPhoneNote(w *synctest.PhoneWorld, path, text string) bool {
	got, ok := w.Phone.ReadNote(synctest.PhoneVault, path)
	return ok && got == text
}

func TestAPhoneGetsANoteWithItsText(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.Computer.WriteNote(synctest.ComputerVault, listPath, "milk")
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)

	w.SyncPhone(t)

	if !hasPhoneNote(w, listPath, "milk") {
		t.Error("the phone has no note with the text milk")
	}
}

func TestAPhoneListsALargeFileAndDoesNotDownloadIt(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)

	if !w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Errorf("absent files = %+v, want the guide", w.Phone.ListAbsent(t, synctest.PhoneVault))
	}
	if _, ok := w.Phone.ReadNote(synctest.PhoneVault, guidePath); ok {
		t.Error("the phone holds the bytes of a file on tap")
	}
}

func TestAPhoneDropsAFileDeletedOnTheComputerFromItsList(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Computer.Vaults.With(synctest.ComputerVault).Remove(guidePath)
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)
	w.Clock.Advance(synctest.RemovalDelay)
	w.SyncComputer(t)

	w.SyncPhone(t)

	if w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the phone still lists a deleted file")
	}
}

func hasComputerNote(w *synctest.PhoneWorld, path, text string) bool {
	got, ok := w.Computer.ReadNote(synctest.ComputerVault, path)
	return ok && got == text
}

func TestDeletingAFileOnThePhoneRemovesItFromTheVault(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	if err := w.Fetch(t.Context(), guidePath); err != nil {
		t.Fatal(err)
	}
	w.Phone.Vaults.With(synctest.PhoneVault).Remove(guidePath)
	w.Clock.Advance(time.Minute)

	w.SyncPhone(t)
	w.SyncComputer(t)

	if _, ok := w.Computer.ReadNote(synctest.ComputerVault, guidePath); ok {
		t.Error("the computer still has a file the phone deleted")
	}
}

func TestDeletingAnAbsentFileOnThePhoneRemovesItFromTheVault(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.WriteGuide(t, guidePath)
	w.Phone.Vaults.With(synctest.PhoneVault).Remove(guidePath)
	w.Clock.Advance(time.Minute)

	w.SyncPhone(t)
	w.SyncComputer(t)

	if _, ok := w.Computer.ReadNote(synctest.ComputerVault, guidePath); ok {
		t.Error("the computer still has a file the phone deleted")
	}
	if w.Phone.IsAbsent(t, synctest.PhoneVault, guidePath) {
		t.Error("the phone still lists a file the person deleted")
	}
}

func TestANoteCreatedOnTheComputerArrivesWhileTheApplicationIsOpenOnThePhone(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	s := &stacktest.Stream{}
	life := newLifecycle(w, s)
	if err := life.Resume(t.Context()); err != nil {
		t.Fatal(err)
	}
	suspendAfter(t, life)
	stacktest.WaitUntil(t, "an open stream", func() bool { return s.CountOpen() == 1 })
	w.Computer.WriteNote(synctest.ComputerVault, listPath, "milk")
	w.Clock.Advance(time.Minute)
	w.SyncComputer(t)

	s.SendHint(synctest.PhoneVault)

	stacktest.WaitUntil(t, "the note on the phone", func() bool { return hasPhoneNote(w, listPath, "milk") })
}

func TestANoteCreatedWithoutTheNetworkIsSentLater(t *testing.T) {
	w := synctest.NewPhoneWorld(t)
	w.Server.SetDown(true)
	w.Phone.WriteNote(synctest.PhoneVault, listPath, "eggs")
	w.Clock.Advance(time.Minute)
	if err := w.Phone.Sync(t.Context(), synctest.PhoneVault); err == nil {
		t.Fatal("a pass succeeded with the server down")
	}
	w.Server.SetDown(false)

	w.SyncPhone(t)
	w.SyncComputer(t)

	if !hasComputerNote(w, listPath, "eggs") {
		t.Error("the computer has no note with the text eggs")
	}
}

// hintLoop reads the stream of the test and passes over each vault a hint names.
type hintLoop struct {
	stream *stacktest.Stream
	pass   interface {
		Execute(ctx context.Context, id domain.VaultID) error
	}
}

func (l hintLoop) Execute(ctx context.Context) error {
	var mu gosync.Mutex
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
