// Package dispatch tracks the calls of a plugin and runs its cleanup after the last handler returns.
package dispatch

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

type call struct {
	cancel context.CancelFunc
}

type timer interface {
	StartTimer(time.Duration) <-chan time.Time
}

// Dispatcher serves calls and tracks handlers that are still running after cancellation.
type Dispatcher struct {
	handler http.Handler
	cleanup func()
	timer   timer
	mu      sync.Mutex
	active  map[*call]struct{}
	stopped bool
	closing bool
	closed  chan struct{}
}

// New returns a dispatcher for handler. Its cleanup runs once after shutdown.
func New(handler http.Handler, cleanup func(), timer timer) *Dispatcher {
	return &Dispatcher{
		handler: handler,
		cleanup: cleanup,
		timer:   timer,
		active:  make(map[*call]struct{}),
		closed:  make(chan struct{}),
	}
}

// ServeHTTP admits ordinary calls until Stop. Shutdown remains available during cleanup.
func (d *Dispatcher) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Shutdown can wait for every other call, including Configure on the same service.
	if r.URL.Path == numenv1connect.PluginLifecycleServiceShutdownProcedure {
		d.handler.ServeHTTP(w, r)
		return
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	current := &call{cancel: cancel}
	d.mu.Lock()
	if d.stopped {
		d.mu.Unlock()
		http.Error(w, "plugin is stopping", http.StatusServiceUnavailable)
		return
	}
	d.active[current] = struct{}{}
	d.mu.Unlock()
	defer d.endCall(current)
	d.handler.ServeHTTP(w, r.WithContext(ctx))
}

func (d *Dispatcher) endCall(current *call) {
	d.mu.Lock()
	delete(d.active, current)
	isLast := d.closing && len(d.active) == 0
	d.mu.Unlock()
	if isLast {
		d.finishClose()
	}
}

// Stop rejects new calls and cancels the contexts of active handlers.
func (d *Dispatcher) Stop() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.stopped {
		return
	}
	d.stopped = true
	for current := range d.active {
		current.cancel()
	}
}

// BeginClose stops calls and returns a channel closed after cleanup.
func (d *Dispatcher) BeginClose() <-chan struct{} {
	d.Stop()
	d.mu.Lock()
	if d.closing {
		d.mu.Unlock()
		return d.closed
	}
	// The last handler runs cleanup even if the shutdown deadline expires.
	d.closing = true
	isIdle := len(d.active) == 0
	d.mu.Unlock()
	if isIdle {
		d.finishClose()
	}
	return d.closed
}

func (d *Dispatcher) finishClose() {
	d.cleanup()
	close(d.closed)
}

// CloseWithin reports whether cleanup finished before the timeout.
func (d *Dispatcher) CloseWithin(timeout time.Duration) bool {
	select {
	case <-d.BeginClose():
		return true
	case <-d.timer.StartTimer(timeout):
		return false
	}
}
