package settingevents

import (
	"testing"
	"time"

	"github.com/rjeczalik/notify"
)

type fileEvent string

func (e fileEvent) Event() notify.Event { return notify.Write }
func (e fileEvent) Path() string        { return string(e) }
func (e fileEvent) Sys() any            { return nil }

// saves runs joinSaves for numen.json with waits the test ends by hand: each wait joinSaves starts
// arrives on waits, and each change on changes.
type saves struct {
	raw     chan notify.EventInfo
	waits   chan chan time.Time
	changes chan struct{}
}

func startSaves(t *testing.T) saves {
	t.Helper()
	s := saves{
		raw:     make(chan notify.EventInfo),
		waits:   make(chan chan time.Time),
		changes: make(chan struct{}, 8),
	}
	quit := make(chan struct{})
	t.Cleanup(func() { close(quit) })
	wait := func() <-chan time.Time {
		elapsed := make(chan time.Time, 1)
		s.waits <- elapsed
		return elapsed
	}
	go joinSaves("numen.json", s.raw, quit, wait, func() { s.changes <- struct{}{} })
	return s
}

func (s saves) send(t *testing.T, path string) {
	t.Helper()
	select {
	case s.raw <- fileEvent(path):
	case <-time.After(5 * time.Second):
		t.Fatal("the event was not taken")
	}
}

func (s saves) takeWait(t *testing.T) chan time.Time {
	t.Helper()
	select {
	case elapsed := <-s.waits:
		return elapsed
	case <-time.After(5 * time.Second):
		t.Fatal("no wait started")
		return nil
	}
}

func (s saves) awaitChange(t *testing.T) {
	t.Helper()
	select {
	case <-s.changes:
	case <-time.After(5 * time.Second):
		t.Fatal("no change was reported")
	}
}

func TestEachEventOfTheFileStartsTheWaitAgainSoABurstIsReadOnceAfterItsLastSave(t *testing.T) {
	s := startSaves(t)

	s.send(t, "/settings/numen.json")
	first := s.takeWait(t)
	s.send(t, "/settings/numen.json")
	second := s.takeWait(t)
	first <- time.Time{}
	second <- time.Time{}
	s.awaitChange(t)

	if len(first) != 1 {
		t.Error("the wait of the first save ended the burst, though the file had an event after it")
	}
}

func TestAnEventOfAnotherFileInTheFolderStartsNoWait(t *testing.T) {
	s := startSaves(t)

	s.send(t, "/settings/numen.json.lock")
	s.send(t, "/settings/numen.json")
	elapsed := s.takeWait(t)
	s.send(t, "/settings/numen.json.lock")
	elapsed <- time.Time{}

	s.awaitChange(t)
}
