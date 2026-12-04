package windowsession

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
)

// FlushKeepOpen has every page write what only it holds and leaves the window open: one of the
// application windows closes while the others go on writing in the same vault.
type FlushKeepOpen struct {
	guard  *Guard
	flush  *PageFlush
	closes *CloseRequests
}

// NewFlushKeepOpen makes the use case over the guard of the window, the flush of its pages and the close
// requests it shares a running flush with.
func NewFlushKeepOpen(guard *Guard, flush *PageFlush, closes *CloseRequests) FlushKeepOpen {
	return FlushKeepOpen{guard: guard, flush: flush, closes: closes}
}

// Execute flushes the pages within the close timeout, then takes writes again and ends the round. It
// returns false, with no write discarded, when a page holds work that needs user confirmation or a
// vault switch flushes. A close that arrives while another close flushes waits for that flush and
// returns its result.
func (u FlushKeepOpen) Execute(ctx context.Context) bool {
	return u.closes.flush(ctx, false, u.flushOnce)
}

func (u FlushKeepOpen) flushOnce(ctx context.Context) bool {
	switch err := u.guard.tryBegin(); {
	case errors.Is(err, window.ErrClosing):
		return true
	case err != nil:
		return false
	}
	defer u.guard.endKeepOpen()

	if !u.flush.Execute(ctx) {
		return false
	}
	u.flush.ReopenWrites()
	u.flush.EndRound()
	return true
}
