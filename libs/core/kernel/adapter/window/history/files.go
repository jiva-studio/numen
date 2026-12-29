package history

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	historyusecase "github.com/jiva-studio/numen/libs/core/kernel/usecase/history"
)

// lastWriteBound is how long the write of the entries left may take when the keeping ends.
const lastWriteBound = time.Second

// Files runs the keeping of the files of the history beside a window, from its start until it closes.
type Files struct {
	keep    *historyusecase.KeepFiles
	report  window.ErrorHandler
	closed  chan struct{}
	closing sync.Once
	running sync.WaitGroup
}

// NewFiles returns the keeping over its use case. A failure goes to report.
func NewFiles(keep *historyusecase.KeepFiles, report window.ErrorHandler) *Files {
	return &Files{keep: keep, report: report, closed: make(chan struct{})}
}

// Start starts the keeping. It ends when Stop is called or ctx ends.
func (f *Files) Start(ctx context.Context) {
	ctx, cancel := context.WithCancel(ctx)
	f.running.Go(func() {
		defer cancel()
		select {
		case <-f.closed:
		case <-ctx.Done():
		}
	})
	f.running.Go(func() {
		f.keep.Execute(ctx, f.report)
	})
}

// Leave writes the entries that are in no file, when the application is left.
func (f *Files) Leave(ctx context.Context) error { return f.keep.WriteLeaving(ctx) }

// Stop ends the keeping, waits for what runs and writes the entries that are in no file, so the index can close
// after it. A call after the first does nothing.
func (f *Files) Stop(ctx context.Context) (err error) {
	f.closing.Do(func() {
		close(f.closed)
		f.running.Wait()
		// The last write has its own time bound, separate from the wait for the running pass.
		last, cancel := context.WithTimeout(context.WithoutCancel(ctx), lastWriteBound)
		defer cancel()
		err = f.Leave(last)
	})
	return err
}
