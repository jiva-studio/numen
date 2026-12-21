package history

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// Trims runs the trims of the history beside a window, and follows the settings of its limits, from its start until
// it closes.
type Trims struct {
	keep    *historyusecase.KeepContentTrimmed
	follow  *historyusecase.FollowLimits
	report  window.ErrorHandler
	closed  chan struct{}
	closing sync.Once
	running sync.WaitGroup
}

// NewTrims returns the trims over the use case that keeps the history within its limits and the one that follows
// them. A trim that fails goes to report.
func NewTrims(keep *historyusecase.KeepContentTrimmed, follow *historyusecase.FollowLimits, report window.ErrorHandler) *Trims {
	return &Trims{keep: keep, follow: follow, report: report, closed: make(chan struct{})}
}

// Start starts the trims. They end when Stop is called or ctx ends.
func (t *Trims) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	t.running.Go(func() {
		defer cancel()
		select {
		case <-t.closed:
		case <-ctx.Done():
		}
	})
	t.running.Go(func() {
		t.follow.Execute(ctx)
	})
	t.running.Go(func() {
		t.keep.Execute(ctx, t.report)
	})
}

// Stop ends the trims and waits for the one that runs, so the index can close after it.
func (t *Trims) Stop(context.Context) error {
	t.closing.Do(func() { close(t.closed) })
	t.running.Wait()
	return nil
}
