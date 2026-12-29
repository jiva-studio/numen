// Package keptfiles runs beside a window the keeping of the files of the data of the vaults.
package keptfiles

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/window"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Keeper keeps the files of one kind of data.
type Keeper interface {
	// Execute keeps the files until ctx ends. A failure goes to report.
	Execute(ctx context.Context, report window.ErrorHandler)
	// WriteLeaving writes what is in no file yet, within its own time bound.
	WriteLeaving(ctx context.Context) error
	// Wake tells the keeping that a file of the data of entryID came from another device.
	Wake(vaultID domain.VaultID, entryID string)
}

// Files runs the keeping of the files of one kind of data beside a window, from its start until it closes.
type Files struct {
	keep    Keeper
	report  window.ErrorHandler
	closed  chan struct{}
	closing sync.Once
	running sync.WaitGroup
}

// NewFiles returns the keeping over its use case. A failure goes to report.
func NewFiles(keep Keeper, report window.ErrorHandler) *Files {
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

// Leave writes what is in no file, when the application is left.
func (f *Files) Leave(ctx context.Context) error { return f.keep.WriteLeaving(ctx) }

// Stop ends the keeping, waits for what runs and writes what is in no file, so the index can close
// after it. A call after the first does nothing.
func (f *Files) Stop(ctx context.Context) (err error) {
	f.closing.Do(func() {
		close(f.closed)
		f.running.Wait()
		err = f.Leave(ctx)
	})
	return err
}
