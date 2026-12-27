package windowsession

import (
	"context"
	"testing"
	"testing/synctest"
	"time"
)

func TestCloseWindowBoundsEachResourceSeparately(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		w := newTestWindow(t, func(deps *Deps) {
			deps.Shutdown.Closers = []CloseFunc{
				func(context.Context) error {
					time.Sleep(2 * ShutdownBound)
					return nil
				},
				func(ctx context.Context) error { return ctx.Err() },
			}
		})

		if err := w.useCases.Closing.Close.Execute(t.Context()); err != nil {
			t.Errorf("the close returned %v, want nil", err)
		}
	})
}
