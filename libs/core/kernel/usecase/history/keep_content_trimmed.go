package history

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/core/kernel/port/machineport"
)

// trimInterval is how often the contents of the history are trimmed while a window is open.
const trimInterval = time.Hour

// KeepContentTrimmed trims the contents of the history when a window starts and every hour after, so the writes
// of a long session do not pass the limit for long.
type KeepContentTrimmed struct {
	trim  *TrimContent
	timer machineport.Timer
}

// NewKeepContentTrimmed returns the use case over the trim and the timer it waits on.
func NewKeepContentTrimmed(trim *TrimContent, timer machineport.Timer) *KeepContentTrimmed {
	return &KeepContentTrimmed{trim: trim, timer: timer}
}

// Execute trims now and every hour after, until ctx ends. A trim that fails goes to report, and the next one runs
// an hour later.
func (u *KeepContentTrimmed) Execute(ctx context.Context, report window.ErrorHandler) {
	for ctx.Err() == nil {
		if err := u.trim.Execute(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
		case <-u.timer.StartTimer(trimInterval):
		}
	}
}
