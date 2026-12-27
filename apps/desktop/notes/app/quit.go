package app

import (
	"context"
	"sync"
)

// visibility is the window going out of sight and returning to it. Hiding
// leaves the page drawing and answering, so what only it holds is passed
// after the window is gone from the screen.
type visibility struct {
	hide func()
	show func()
}

// vaultFlush has every page write what only it holds before a window closes or the application quits.
// Close requests that arrive while a flush runs share its result.
type vaultFlush interface {
	FlushPending(ctx context.Context) bool
	FlushPendingKeepOpen(ctx context.Context) bool
	CanQuit() bool
}

func closeWindow(
	ctx context.Context,
	g vaultFlush,
	s visibility,
	confirm func(context.Context) bool,
	retry func(),
) bool {
	return closeAfterFlush(ctx, g.FlushPending, s, confirm, retry)
}

func closeAfterFlush(
	ctx context.Context,
	flush func(context.Context) bool,
	s visibility,
	confirm func(context.Context) bool,
	retry func(),
) bool {
	s.hide()
	if flush(context.WithoutCancel(ctx)) {
		return false
	}
	s.show()
	go func() {
		if confirm(ctx) {
			retry()
		}
	}()
	return false
}

// windowTracker tracks active open windows and waits for in-flight closes
// before selecting a final close.
type windowTracker struct {
	mu           sync.Mutex
	cond         *sync.Cond
	count        int
	closingCount int
}

func newWindowTracker() *windowTracker {
	tracker := &windowTracker{}
	tracker.cond = sync.NewCond(&tracker.mu)
	return tracker
}

func (t *windowTracker) addWindow() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count++
	t.cond.Broadcast()
}

func (t *windowTracker) beginClose() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for t.count-t.closingCount <= 1 && t.closingCount > 0 {
		t.cond.Wait()
	}
	isLast := t.count <= 1
	t.closingCount++
	return isLast
}

func (t *windowTracker) finishClose(isClosed bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if isClosed && t.count > 0 {
		t.count--
	}
	t.closingCount--
	t.cond.Broadcast()
}

func handleWindowClosing(
	ctx context.Context,
	tracker *windowTracker,
	g vaultFlush,
	s visibility,
	confirm func(context.Context) bool,
	retry func(),
) bool {
	isLast := tracker.beginClose()
	isClosed := false
	defer func() {
		tracker.finishClose(isClosed)
	}()
	if isLast {
		isClosed = closeWindow(ctx, g, s, confirm, retry)
	} else {
		isClosed = closeAfterFlush(ctx, g.FlushPendingKeepOpen, s, confirm, retry)
	}
	return isClosed
}

func requestQuit(g vaultFlush, s visibility, quit func()) bool {
	if g.CanQuit() {
		return true
	}
	go func() {
		s.hide()
		if g.FlushPending(context.Background()) || !g.CanQuit() {
			quit()
			return
		}
		s.show()
	}()
	return false
}
