package windowsession

import (
	"context"
	"errors"
	"runtime"
	"testing"
	"testing/synctest"
	"time"
)

func startFlush(t *testing.T, flush func(context.Context) bool) <-chan bool {
	t.Helper()
	result := make(chan bool, 1)
	go func() { result <- flush(t.Context()) }()
	return result
}

func receiveFlush(t *testing.T, result <-chan bool) bool {
	t.Helper()
	select {
	case isFlushed := <-result:
		return isFlushed
	case <-time.After(10 * time.Second):
		t.Fatal("a close request was never answered")
		return false
	}
}

func TestCloseRequestsDuringACloseFlushShareItsResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newTestWindow(t, nil)
		w.open(t, garden())
		w.pages.isAsking = true
		w.pages.holdNextFlush()

		first := startFlush(t, w.useCases.Closing.Flush.Execute)
		w.pages.waitUntilHeld(t)
		second := startFlush(t, w.useCases.Closing.Flush.Execute)
		synctest.Wait()
		w.pages.release()

		if receiveFlush(t, first) || receiveFlush(t, second) {
			t.Error("a close request let the window go with a page awaiting an answer")
		}
		if count := w.pages.getFlushCount(); count != 1 {
			t.Errorf("two close requests flushed the pages %d times, want 1", count)
		}
	})
}

func TestAWindowCloseDuringAQuitSharesItsResult(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newTestWindow(t, nil)
		w.open(t, garden())
		w.pages.holdNextFlush()

		quit := startFlush(t, w.useCases.Closing.Flush.Execute)
		w.pages.waitUntilHeld(t)
		windowClose := startFlush(t, w.useCases.Closing.FlushKeepOpen.Execute)
		synctest.Wait()
		w.pages.release()

		if !receiveFlush(t, quit) || !receiveFlush(t, windowClose) {
			t.Fatal("a close request with every page written kept the window")
		}
		if count := w.pages.getFlushCount(); count != 1 {
			t.Errorf("the quit and the window close flushed the pages %d times, want 1", count)
		}
		if !w.useCases.Closing.Flush.IsClosed() {
			t.Error("the window is not closed after the quit flushed it")
		}
	})
}

func TestAQuitDuringAWindowCloseFlushesAgainAfterIt(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := newTestWindow(t, nil)
		w.open(t, garden())
		w.pages.holdNextFlush()

		windowClose := startFlush(t, w.useCases.Closing.FlushKeepOpen.Execute)
		w.pages.waitUntilHeld(t)
		quit := startFlush(t, w.useCases.Closing.Flush.Execute)
		synctest.Wait()
		w.pages.release()

		if !receiveFlush(t, windowClose) || !receiveFlush(t, quit) {
			t.Fatal("a close request with every page written kept the window")
		}
		if count := w.pages.getFlushCount(); count != 2 {
			t.Errorf("the window close and the quit flushed the pages %d times, want 2", count)
		}
		if !w.useCases.Closing.Flush.IsClosed() {
			t.Error("the window is not closed after the quit flushed it")
		}
	})
}

func TestOnlyAQuitThatWritesEveryPageClosesTheWindow(t *testing.T) {
	w := newTestWindow(t, nil)
	w.open(t, garden())
	closing := w.useCases.Closing

	w.pages.isAsking = true
	if closing.Flush.Execute(t.Context()) || closing.Flush.IsClosed() {
		t.Fatal("a quit with a page awaiting an answer closed the window")
	}
	w.pages.isAsking = false
	if !closing.FlushKeepOpen.Execute(t.Context()) || closing.Flush.IsClosed() {
		t.Fatal("a window close while another window stays closed the window")
	}
	if !closing.Flush.Execute(t.Context()) || !closing.Flush.IsClosed() {
		t.Error("the window is not closed after a quit wrote every page")
	}
}

func TestACloseFlushEndsAtTheCloseTimeoutWhenAPageDoesNotAnswer(t *testing.T) {
	w := newTestWindow(t, nil)
	w.open(t, garden())
	w.pages.isSilent = true

	result := startFlush(t, w.useCases.Closing.Flush.Execute)

	if !receiveFlush(t, result) {
		t.Fatal("the close did not leave the silent page behind")
	}
	w.pages.mu.Lock()
	end := w.pages.silentEnd
	w.pages.mu.Unlock()
	if !errors.Is(end, context.DeadlineExceeded) {
		t.Errorf("the silent page was asked until %v, want the close timeout", end)
	}
}

func TestCloseRequestsAfterAnAbandonedFlushRunTheirOwn(t *testing.T) {
	var requests CloseRequests
	abandoned := make(chan struct{})
	go func() {
		defer close(abandoned)
		requests.flush(t.Context(), true, func(context.Context) bool {
			runtime.Goexit()
			return true
		})
	}()
	<-abandoned

	next := startFlush(t, func(ctx context.Context) bool {
		return requests.flush(ctx, true, func(context.Context) bool { return true })
	})
	if !receiveFlush(t, next) {
		t.Error("the close request after an abandoned flush was not flushed")
	}
}
