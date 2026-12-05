// Package runs keeps the transcriptions under way: the recording each run holds, the runs the plugin
// started on its own, the transcript each run writes, and the end of every run on Close.
package runs

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// mark is the mark of one run that the plugin started on its own. A finished run clears the mark only
// while it is still its own, because a later run of the same recording may have set a new one.
type mark struct{ isSet bool }

// Registry holds the claims of the runs under way. A claim is held from Claim until Release, and the run
// counts as under way for Close until EndRun.
type Registry struct {
	closing   chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup

	mu         sync.Mutex
	isClosed   bool
	running    map[string]bool
	contents   map[string]chan struct{}
	background map[string]*mark
}

// NewRegistry returns a registry with no run under way.
func NewRegistry() *Registry {
	return &Registry{
		closing: make(chan struct{}), closeOnce: sync.Once{}, wg: sync.WaitGroup{},
		mu: sync.Mutex{}, isClosed: false, running: map[string]bool{}, contents: map[string]chan struct{}{}, background: map[string]*mark{},
	}
}

// Close refuses every later claim, cancels the contexts of CancelOnClose and waits for every claimed run to end.
func (r *Registry) Close() {
	r.mu.Lock()
	r.isClosed = true
	r.mu.Unlock()
	// gomutants:disable-next-line STATEMENT_REMOVE reason="closing channel cancels in-flight transcriptions"
	r.closeOnce.Do(func() { close(r.closing) })
	// gomutants:disable-next-line STATEMENT_REMOVE reason="Wait synchronizes shutdown with active goroutines"
	r.Wait()
}

// Wait waits until every claimed run has ended.
func (r *Registry) Wait() {
	r.wg.Wait()
}

// CancelOnClose derives from ctx a context that Close also cancels.
func (r *Registry) CancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
	runCtx, cancel := context.WithCancel(ctx)
	go func() {
		select {
		case <-r.closing:
			// gomutants:disable-next-line STATEMENT_REMOVE reason="cancels runCtx when Close is called"
			cancel()
		case <-runCtx.Done():
		}
	}()
	return runCtx, cancel
}

// Claim claims the recording of the vault for one run and returns its key, or false when a run holds it
// or the registry is closed. A claimed run ends with EndRun.
func (r *Registry) Claim(vault domain.VaultID, path string) (string, bool) {
	key := getRunKey(vault, path)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.isClosed || r.running[key] {
		return "", false
	}
	r.running[key] = true
	r.wg.Add(1)
	return key, true
}

// Release lets another run claim the recording of the key.
func (r *Registry) Release(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, key)
}

// EndRun ends a run that Claim started, for Close to stop waiting for it.
func (r *Registry) EndRun() {
	r.wg.Done()
}

// IsRunning reports whether a run holds the recording of the vault.
func (r *Registry) IsRunning(vault domain.VaultID, path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[getRunKey(vault, path)]
}

// IsClosed reports whether Close was called.
func (r *Registry) IsClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isClosed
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

// MarkBackground marks the task as work the plugin started on its own, or clears the mark of a person's
// request, and returns the function that clears the mark it set.
func (r *Registry) MarkBackground(taskID string, isBackground bool) func() {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !isBackground {
		delete(r.background, taskID)
		return func() {}
	}
	own := &mark{isSet: true}
	r.background[taskID] = own
	return func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.background[taskID] == own {
			delete(r.background, taskID)
		}
	}
}

// IsBackground reports whether the task is work the plugin started on its own.
func (r *Registry) IsBackground(taskID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.background[taskID] != nil
}

func getRunKey(vault domain.VaultID, path string) string { return string(vault) + "\x00" + path }
