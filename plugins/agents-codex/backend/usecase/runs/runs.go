// Package runs keeps the runs of the program the plugin started, from their start until Close ends them.
package runs

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/plugins/agents-codex/backend/ports"
)

// ErrClosed is the error of a run begun after Close.
var ErrClosed = errors.New("the plugin is stopping")

// Runs gives each run a context that Close cancels, and the one folder the tasks run in, which Close
// removes. Close also returns the failures to stop serving the tools of the tasks.
type Runs struct {
	tempDirs  ports.TempDirs
	mu        sync.Mutex
	running   sync.WaitGroup
	cancels   map[uint64]context.CancelFunc
	nextRun   uint64
	isClosed  bool
	dir       string
	cleanErrs error
}

// New creates Runs whose tasks run in one temporary folder, made on first use.
func New(tempDirs ports.TempDirs) *Runs {
	return &Runs{
		tempDirs: tempDirs, mu: sync.Mutex{}, running: sync.WaitGroup{}, cancels: map[uint64]context.CancelFunc{},
		nextRun: 0, isClosed: false, dir: "", cleanErrs: nil,
	}
}

// Begin starts a run and returns its context, canceled by Close, and the function that ends the run. A
// run begun after Close is refused with ErrClosed.
func (r *Runs) Begin(ctx context.Context) (context.Context, func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed {
		return nil, nil, ErrClosed
	}
	r.running.Add(1)
	runCtx, cancel := context.WithCancel(ctx)
	r.nextRun++
	run := r.nextRun
	r.cancels[run] = cancel
	return runCtx, func() {
		r.mu.Lock()
		delete(r.cancels, run)
		r.mu.Unlock()
		cancel()
		r.running.Done()
	}, nil
}

// GetDir returns the folder the tasks run in, created on the first call.
func (r *Runs) GetDir() (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dir == "" {
		dir, err := r.tempDirs.Create()
		if err != nil {
			return "", fmt.Errorf("create the folder the program runs in: %w", err)
		}
		r.dir = dir
	}
	return r.dir, nil
}

// KeepError keeps a failure to stop serving the tools of a task, for Close to return.
func (r *Runs) KeepError(err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanErrs = errors.Join(r.cleanErrs, err)
}

// Close ends every run, waits for it, refuses further runs and removes the folder of the tasks. It returns
// the kept failures as well.
func (r *Runs) Close() error {
	r.mu.Lock()
	if r.isClosed {
		r.mu.Unlock()
		return nil
	}
	r.isClosed = true
	for _, cancel := range r.cancels {
		cancel()
	}
	r.mu.Unlock()
	r.running.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.dir == "" {
		return r.cleanErrs
	}
	if err := r.tempDirs.Remove(r.dir); err != nil {
		return errors.Join(r.cleanErrs, fmt.Errorf("remove the folder of the tasks: %w", err))
	}
	return r.cleanErrs
}
