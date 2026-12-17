package settingevents

import (
	"runtime"
	"strings"
	"sync/atomic"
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

// The end of the watch returns after the change being handled has ended, so nothing reads the file after the
// watch ended.
func TestTheEndOfTheWatchWaitsForTheChangeBeingHandled(t *testing.T) {
	raw := make(chan notify.EventInfo)
	elapsed := make(chan time.Time, 1)
	elapsed <- time.Time{}
	entered, release := make(chan struct{}), make(chan struct{})
	var handled atomic.Bool
	stop := runSaves("numen.json", raw, func() {}, func() <-chan time.Time { return elapsed }, func() {
		close(entered)
		<-release
		handled.Store(true)
	})
	raw <- fileEvent("/settings/numen.json")
	<-entered

	stopped := make(chan bool)
	go func() {
		stop()
		stopped <- handled.Load()
	}()
	waitForStopWaiting(t)
	close(release)

	if !<-stopped {
		t.Error("the watch ended while a change was being handled")
	}
}

// waitForStopWaiting returns once the end of the watch waits for the change being handled. A wait on a
// channel marks nothing a test can receive, so the stacks of the goroutines are read.
func waitForStopWaiting(t *testing.T) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	for !isStopWaiting() {
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatal("the end of the watch did not wait for the change being handled")
		}
	}
}

func isStopWaiting() bool {
	stacks := make([]byte, 1<<20)
	stacks = stacks[:runtime.Stack(stacks, true)]
	for one := range strings.SplitSeq(string(stacks), "\n\n") {
		header, frames, _ := strings.Cut(one, "\n")
		if strings.Contains(header, "[chan receive") && strings.HasPrefix(frames, "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/settingevents.runSaves.func2(") {
			return true
		}
	}
	return false
}
