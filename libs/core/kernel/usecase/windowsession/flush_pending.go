package windowsession

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
)

// FlushPending has every page write what only it holds, then waits for the writes already taken.
type FlushPending struct {
	guard  *Guard
	flush  *PageFlush
	closes *CloseRequests
}

// NewFlushPending makes the use case over the guard of the window, the flush of its pages and the close
// requests it shares a running flush with.
func NewFlushPending(guard *Guard, flush *PageFlush, closes *CloseRequests) FlushPending {
	return FlushPending{guard: guard, flush: flush, closes: closes}
}

// Execute flushes the pages within the close timeout. Calling it again returns true immediately.
// It returns false, with no write discarded, when a page holds work that needs
// user confirmation. A close that arrives while another close flushes waits for
// that flush and returns its result; one that arrives while a vault switch
// flushes returns false: the window stays, and the next close flushes again.
func (u FlushPending) Execute(ctx context.Context) bool {
	return u.closes.flush(ctx, true, u.flushOnce)
}

// IsClosed reports whether a flush has written every page for the close. It does not wait for a flush
// that runs.
func (u FlushPending) IsClosed() bool {
	return u.guard.isClosed()
}

func (u FlushPending) flushOnce(ctx context.Context) bool {
	switch err := u.guard.tryBegin(); {
	case errors.Is(err, window.ErrClosing):
		return true
	case err != nil:
		return false
	}

	flushed := u.flush.Execute(ctx)
	u.guard.end(flushed)
	return flushed
}
