package readstate_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/readstate"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

const gap = 20 * time.Millisecond

var errNotStarted = errors.New("the connection did not start")

func TestAUseAfterTheGapOfAFailureRunsTheReadAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock := testsupport.NewClock()
		reads := readstate.New(clock, gap)
		defer reads.Stop()
		count := 0
		read := func() {
			count++
			reads.Record(nil)
		}

		reads.Record(errNotStarted)
		clock.Advance(gap - time.Nanosecond)
		reads.RunIfDue(read)
		synctest.Wait()
		if count != 0 {
			t.Fatalf("a use before the gap ran %d reads", count)
		}

		clock.Advance(time.Nanosecond)
		reads.RunIfDue(read)
		synctest.Wait()
		if count != 1 {
			t.Fatalf("a use at the gap ran %d reads, want 1", count)
		}

		clock.Advance(gap)
		reads.RunIfDue(read)
		synctest.Wait()
		if count != 1 {
			t.Errorf("a use after a read that succeeded ran %d reads, want 1 in all", count)
		}
	})
}

func TestAWatchingHandlerGetsTheLastOutcomeAndEachAfterIt(t *testing.T) {
	clock := testsupport.NewClock()
	reads := readstate.New(clock, gap)
	defer reads.Stop()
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

	clock.Advance(gap)
	reads.RunIfDue(func() { t.Error("a forgotten failure started a read") })
	reads.Stop()
}

func TestStopEndsTheBoundContextAndWaitsForTheRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		clock := testsupport.NewClock()
		reads := readstate.New(clock, gap)
		reads.Record(errNotStarted)
		clock.Advance(gap)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		reads.Bind(ctx, cancel)
		started := make(chan struct{})
		isDone := false
		reads.RunIfDue(func() {
			close(started)
			<-ctx.Done()
			isDone = true
		})
		<-started

		reads.Stop()

		if !isDone {
			t.Error("Stop returned before the read it started")
		}
		reads.RunIfDue(func() { t.Error("stopped reads ran again") })
		synctest.Wait()
	})
}
