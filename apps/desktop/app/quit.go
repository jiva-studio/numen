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
		return true
	}
	s.show()
	go func() {
		if confirm(ctx) {
			retry()
		}
	}()
	return false
}

// windowTracker tracks active open windows and claims each close atomically.
type windowTracker struct {
	mu    sync.Mutex
	count int
}

func newWindowTracker() *windowTracker {
	return &windowTracker{}
}

func (t *windowTracker) addWindow() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.count++
}

func (t *windowTracker) claimClose() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.count > 0 {
		t.count--
	}
	return t.count == 0
}

func (t *windowTracker) getCount() int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.count
}

func handleWindowClosing(
	ctx context.Context,
	tracker *windowTracker,
	g vaultFlush,
	s visibility,
	confirm func(context.Context) bool,
	retry func(),
) bool {
	var isClosed bool
	if tracker.claimClose() {
		isClosed = closeWindow(ctx, g, s, confirm, retry)
	} else {
		isClosed = closeAfterFlush(ctx, g.FlushPendingKeepOpen, s, confirm, retry)
	}
	if !isClosed {
		tracker.addWindow()
		return false
	}
	return true
}

func requestQuit(g vaultFlush, s visibility, quit func()) bool {
	if g.CanQuit() {
		return true
	}
	go func() {
		s.hide()
		if g.FlushPending(context.Background()) {
			quit()
			return
		}
		s.show()
	}()
	return false
}
