// Package runs counts the transcriptions under way, so one recording has one run and the plugin closes after the last.
package runs

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

var errClosed = errors.New("the plugin is closing")

// Registry holds the claims of the runs under way. A claim is held from Claim until Release, and the run
// counts as under way for Close until End.
type Registry struct {
	closing   chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup

	mu        sync.Mutex
	hasClosed bool
	running   map[string]bool
	contents  map[string]chan struct{}
}

// New returns a registry with no run under way.
func New() *Registry {
	return &Registry{
		closing: make(chan struct{}), closeOnce: sync.Once{}, wg: sync.WaitGroup{},
		mu: sync.Mutex{}, hasClosed: false, running: map[string]bool{}, contents: map[string]chan struct{}{},
	}
}

// Close refuses every later claim, cancels the contexts of CancelOnClose and waits for every claimed run to end.
func (r *Registry) Close() {
	r.mu.Lock()
	r.hasClosed = true
	r.mu.Unlock()
	r.closeOnce.Do(func() { close(r.closing) })
	r.wg.Wait()
}

// CancelOnClose derives from ctx a context that Close also cancels.
func (r *Registry) CancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-r.closing:
			cancel()
		case <-runCtx.Done():
		}
	}()
	return runCtx, cancel
}

// Claim claims the recording of the vault for one run, or returns false when a run holds it. A claimed run ends with End.
// It fails once the registry is closed.
func (r *Registry) Claim(vault domain.VaultID, path string) (bool, error) {
	key := getRunKey(vault, path)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.hasClosed {
		return false, errClosed
	}
	if r.running[key] {
		return false, nil
	}
	r.running[key] = true
	r.wg.Add(1)
	return true, nil
}

// Release lets another run claim the recording.
func (r *Registry) Release(vault domain.VaultID, path string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, getRunKey(vault, path))
}

// End ends a run that Claim started, for Close to stop waiting for it.
func (r *Registry) End() {
	r.wg.Done()
}

// IsRunning reports whether a run holds the recording of the vault.
func (r *Registry) IsRunning(vault domain.VaultID, path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[getRunKey(vault, path)]
}

// LockContent waits until no other run writes the transcript of the key in the vault and returns the
// function that unlocks it. notifyWaiting is called each time the lock is found held.
func (r *Registry) LockContent(ctx context.Context, vault domain.VaultID, key string, notifyWaiting func()) (func(), error) {
	id := string(vault) + "\x00" + key
	for {
		r.mu.Lock()
		held, isHeld := r.contents[id]
		if !isHeld {
			done := make(chan struct{})
			r.contents[id] = done
			r.mu.Unlock()
			return func() {
				r.mu.Lock()
				delete(r.contents, id)
				r.mu.Unlock()
				close(done)
			}, nil
		}
		r.mu.Unlock()
		notifyWaiting()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func getRunKey(vault domain.VaultID, path string) string { return string(vault) + "\x00" + path }
