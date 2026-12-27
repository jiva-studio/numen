package devicelink

import (
	"context"
	"errors"
	"testing"
	"time"
)

func newWaitingWork() (*GetLinkWork, *timerClock) {
	now := time.Date(2026, time.November, 22, 12, 0, 0, 0, time.UTC)
	clock := &timerClock{now: now, ch: make(chan time.Time, 1)}
	return &GetLinkWork{links: newLinkStore(&changeSignal{}), clock: clock}, clock
}

func TestGetLinkWork_WithoutAWaitStartsNoTimer(t *testing.T) {
	work, clock := newWaitingWork()
	got, err := work.Execute(t.Context(), 0, 0)
	if err != nil || got.Version != 0 || clock.lastWait != 0 {
		t.Fatalf("GetLinkWork = (%+v, %v) after a wait of %v", got, err, clock.lastWait)
	}
}

func TestGetLinkWork_WaitsNoLongerThanTheMaximum(t *testing.T) {
	work, clock := newWaitingWork()
	clock.ch <- clock.now
	if _, err := work.Execute(t.Context(), 0, time.Hour); err != nil || clock.lastWait != maxLinkWait {
		t.Fatalf("GetLinkWork = %v after a wait of %v, want %v", err, clock.lastWait, maxLinkWait)
	}
}

func TestGetLinkWork_StopsWhenTheCallIsCanceled(t *testing.T) {
	work, _ := newWaitingWork()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := work.Execute(ctx, 0, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("GetLinkWork = %v, want context.Canceled", err)
	}
}
