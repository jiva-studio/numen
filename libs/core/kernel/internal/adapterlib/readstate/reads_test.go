package readstate_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/readstate"
)

const gap = 20 * time.Millisecond

var errNotStarted = errors.New("the connection did not start")

func waitUntil(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for !condition() {
		select {
		case <-deadline:
			t.Fatal("the condition did not hold in time")
		case <-time.After(5 * time.Millisecond):
		}
	}
}

// A use after the gap that follows a failed read runs the read again; a use before it, or after a read that
// succeeded, runs nothing.
func TestAUseAfterTheGapOfAFailureRunsTheReadAgain(t *testing.T) {
	reads := readstate.New(gap)
	t.Cleanup(reads.Stop)
	var count atomic.Int32
	read := func() {
		count.Add(1)
		reads.Record(nil)
	}

	reads.Record(errNotStarted)
	reads.RunIfDue(read)
	if got := count.Load(); got != 0 {
		t.Fatalf("a use before the gap ran %d reads", got)
	}

	waitUntil(t, func() bool {
		reads.RunIfDue(read)
		return count.Load() == 1
	})

	reads.RunIfDue(read)
	if got := count.Load(); got != 1 {
		t.Errorf("a use after a read that succeeded ran %d reads, want 1 in all", got)
	}
}

// A handler watched after a read gets its outcome at once, and each outcome after it; Forget passes it nil.
func TestAWatchingHandlerGetsTheLastOutcomeAndEachAfterIt(t *testing.T) {
	reads := readstate.New(time.Hour)
	t.Cleanup(reads.Stop)
	var got []error
	reads.Watch(func(err error) { got = append(got, err) })
	if len(got) != 0 {
		t.Fatalf("a watch before any read passed %v", got)
	}
	reads.Record(errNotStarted)

	var later []error
	reads.Watch(func(err error) { later = append(later, err) })
	reads.Forget()
	reads.Forget()

	if len(got) != 1 || !errors.Is(got[0], errNotStarted) {
		t.Errorf("the first handler got %v, want the failure", got)
	}
	if len(later) != 2 || !errors.Is(later[0], errNotStarted) || later[1] != nil {
		t.Errorf("the handler watched after the failure got %v, want the failure, then nil once", later)
	}
}

// Stop runs no read again, cancels the bound context and waits for the read it started.
func TestStopEndsTheBoundContextAndWaitsForTheRead(t *testing.T) {
	reads := readstate.New(time.Millisecond)
	reads.Record(errNotStarted)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reads.Bind(ctx, cancel)
	started := make(chan struct{})
	var isDone atomic.Bool
	waitUntil(t, func() bool {
		reads.RunIfDue(func() {
			close(started)
			<-ctx.Done()
			isDone.Store(true)
		})
		select {
		case <-started:
			return true
		default:
			return false
		}
	})

	reads.Stop()

	if !isDone.Load() {
		t.Error("Stop returned before the read it started")
	}
	var count atomic.Int32
	reads.RunIfDue(func() { count.Add(1) })
	if got := count.Load(); got != 0 {
		t.Errorf("stopped reads ran %d reads", got)
	}
}
