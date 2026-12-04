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

// windowTracker tracks active open windows and returns whether a closing window is the last.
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

func (t *windowTracker) isLastWindow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.count <= 1
}

func (t *windowTracker) closeSecondaryWindow() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.count > 1 {
		t.count--
		return true
	}
	return false
}

func handleWindowClosing(
	ctx context.Context,
	tracker *windowTracker,
	g vaultFlush,
	s visibility,
	confirm func(context.Context) bool,
	retry func(),
) bool {
	if tracker.isLastWindow() {
		return closeWindow(ctx, g, s, confirm, retry)
	}
	if !closeAfterFlush(ctx, g.FlushPendingKeepOpen, s, confirm, retry) {
		return false
	}
	tracker.closeSecondaryWindow()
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
