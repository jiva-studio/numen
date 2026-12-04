// Package runs keeps the runs of the program the plugin started, from their start until Close ends them.
package runs

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// ErrClosed is the error of a run begun after Close.
var ErrClosed = errors.New("the plugin is stopping")

// TempDirs creates the folder the runs start in and removes it.
type TempDirs interface {
	Create() (string, error)
	Remove(dir string) error
}

// Runs gives each run a context that Close cancels, and the one folder the runs start in, which Close
// removes. Close also returns the failures to release what the runs held.
type Runs struct {
	tempDirs  TempDirs
	mu        sync.Mutex
	running   sync.WaitGroup
	closing   chan struct{}
	isClosed  bool
	dir       string
	cleanErrs error
}

// New creates Runs whose runs start in one temporary folder, made on first use.
func New(tempDirs TempDirs) *Runs {
	return &Runs{
		tempDirs: tempDirs, mu: sync.Mutex{}, running: sync.WaitGroup{}, closing: make(chan struct{}),
		isClosed: false, dir: "", cleanErrs: nil,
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
	ended := make(chan struct{})
	go func() {
		select {
		case <-r.closing:
			cancel()
		case <-ended:
		}
	}()
	return runCtx, func() {
		close(ended)
		cancel()
		r.running.Done()
	}, nil
}

// GetDir returns the folder the runs start in, created on the first call.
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

// KeepError keeps a failure to release what a run held, for Close to return.
func (r *Runs) KeepError(err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanErrs = errors.Join(r.cleanErrs, err)
}

// Close ends every run, waits for it, refuses further runs and removes the folder of the runs. It returns
// the kept failures as well.
func (r *Runs) Close() error {
	r.mu.Lock()
	if r.isClosed {
		r.mu.Unlock()
		return nil
	}
	r.isClosed = true
	close(r.closing)
	r.mu.Unlock()
	r.running.Wait()
	r.mu.Lock()
	defer r.mu.Unlock()
	err := r.cleanErrs
	r.cleanErrs = nil
	if r.dir == "" {
		return err
	}
	if removeErr := r.tempDirs.Remove(r.dir); removeErr != nil {
		return errors.Join(err, fmt.Errorf("remove the folder of the runs: %w", removeErr))
	}
	return err
}
