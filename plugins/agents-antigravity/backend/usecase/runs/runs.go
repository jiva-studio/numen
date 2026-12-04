// Package runs keeps the runs of the program the plugin started, from their start until Close ends them.
package runs

import (
	"context"
	"errors"
	"sync"
)

// ErrClosed is the error of a run begun after Close.
var ErrClosed = errors.New("the plugin is stopping")

// Runs gives each run a context that Close cancels. Close also returns the failures to end the endpoints
// of the runs.
type Runs struct {
	mu        sync.Mutex
	running   sync.WaitGroup
	closing   chan struct{}
	isClosed  bool
	cleanErrs error
}

// New creates Runs that accept runs until Close.
func New() *Runs {
	return &Runs{mu: sync.Mutex{}, running: sync.WaitGroup{}, closing: make(chan struct{}), isClosed: false, cleanErrs: nil}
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

// KeepError keeps a failure to end the endpoint of a run, for Close to return.
func (r *Runs) KeepError(err error) {
	if err == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cleanErrs = errors.Join(r.cleanErrs, err)
}

// Close ends every run, waits for it and refuses further runs. It returns the kept failures.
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
	return err
}
