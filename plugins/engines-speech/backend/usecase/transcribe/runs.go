package transcribe

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// registry holds the claims of the runs under way. A claim is held from claim until release, and the run
// counts as under way for close until endRun.
type registry struct {
	closing   chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup

	mu       sync.Mutex
	isClosed bool
	running  map[string]bool
	contents map[string]chan struct{}
}

// newRegistry returns a registry with no run under way.
func newRegistry() *registry {
	return &registry{
		closing: make(chan struct{}), closeOnce: sync.Once{}, wg: sync.WaitGroup{},
		mu: sync.Mutex{}, isClosed: false, running: map[string]bool{}, contents: map[string]chan struct{}{},
	}
}

// close refuses every later claim, cancels the contexts of cancelOnClose and waits for every claimed run to end.
func (r *registry) close() {
	r.mu.Lock()
	r.isClosed = true
	r.mu.Unlock()
	r.closeOnce.Do(func() { close(r.closing) })
	r.wg.Wait()
}

// cancelOnClose derives from ctx a context that close also cancels.
func (r *registry) cancelOnClose(ctx context.Context) (context.Context, context.CancelFunc) {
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

// claim claims the recording of the vault for one run and returns its key, or false when a run holds it
// or the registry is closed. A claimed run ends with endRun.
func (r *registry) claim(vault domain.VaultID, path string) (string, bool) {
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

// release lets another run claim the recording of the key.
func (r *registry) release(key string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.running, key)
}

// endRun ends a run that claim started, for close to stop waiting for it.
func (r *registry) endRun() {
	r.wg.Done()
}

// isRunning reports whether a run holds the recording of the vault.
func (r *registry) isRunning(vault domain.VaultID, path string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running[getRunKey(vault, path)]
}

// hasClosed reports whether close was called.
func (r *registry) hasClosed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.isClosed
}

// lockContent waits until no other run writes the transcript of the key in the vault and returns the
// function that unlocks it. notifyWaiting is called each time the lock is found held.
func (r *registry) lockContent(ctx context.Context, vault domain.VaultID, key string, notifyWaiting func()) (func(), error) {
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
