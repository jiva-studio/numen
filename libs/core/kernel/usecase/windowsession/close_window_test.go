package windowsession

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestAResourceThatClosesSlowlyLeavesTheNextOneItsWholeTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		var left time.Duration
		w := newTestWindow(t, func(deps *Deps) {
			deps.Shutdown.Closers = []CloseFunc{
				func(context.Context) error {
					time.Sleep(2 * ShutdownBound)
					return nil
				},
				func(ctx context.Context) error {
					deadline, _ := ctx.Deadline()
					left = time.Until(deadline)
					return ctx.Err()
				},
			}
		})

		if err := w.useCases.Closing.Close.Execute(t.Context()); err != nil {
			t.Errorf("the close returned %v, want nil", err)
		}

		if left != ShutdownBound {
			t.Errorf("the second resource had %v to close, want %v", left, ShutdownBound)
		}
	})
}
