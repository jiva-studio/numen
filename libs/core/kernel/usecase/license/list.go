package license

import (
	"context"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/license"
)

const revalidateTimeout = time.Minute

// Verifier verifies a stored license online.
type Verifier interface {
	Execute(ctx context.Context, licenseID string) (license.Info, error)
}

type workOwner interface {
	begin(cancel context.CancelFunc) (uint64, bool)
	end(id uint64, cancel context.CancelFunc)
	close(ctx context.Context) error
}

// List returns every license declared by the installed plugins together with its activation state
// on this machine.
type List struct {
	operation
	verify Verifier
	work   workOwner
}

type backgroundWork struct {
	mu       sync.Mutex
	isClosed bool
	nextID   uint64
	cancels  map[uint64]context.CancelFunc
	running  sync.WaitGroup
}

// NewList returns the use case that lists all declared licenses and revalidates stale ones through verify.
func NewList(deps Deps, verify Verifier) *List {
	return &List{operation: deps.base, verify: verify, work: &backgroundWork{}}
}

// Execute returns the licenses in the order of their merged declarations, and schedules background
// revalidation for any stored license whose verification TTL has elapsed.
func (u *List) Execute(ctx context.Context) ([]license.Info, error) {
	u.gate.Lock()
	decls := u.listDeclarations()
	infos := make([]license.Info, 0, len(decls))
	var staleIDs []string
	for _, decl := range decls {
		info, needsValidation, err := u.buildInfo(ctx, decl)
		if err != nil {
			u.gate.Unlock()
			return nil, err
		}
		if needsValidation {
			staleIDs = append(staleIDs, decl.ID)
		}
		infos = append(infos, info)
	}
	u.gate.Unlock()

	if len(staleIDs) > 0 && u.validator != nil && u.verify != nil {
		u.startRevalidation(ctx, staleIDs)
	}
	return infos, nil
}

// Close cancels running background revalidations and waits for them to finish or for ctx to end.
func (u *List) Close(ctx context.Context) error {
	if u.work == nil {
		return nil
	}
	return u.work.close(ctx)
}

func (u *List) startRevalidation(ctx context.Context, licenseIDs []string) {
	ownerCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	id, ok := u.work.begin(cancel)
	if !ok {
		cancel()
		return
	}
	go func() {
		defer u.work.end(id, cancel)
		u.revalidateInBackground(ownerCtx, licenseIDs)
	}()
}

func (u *List) revalidateInBackground(ownerCtx context.Context, licenseIDs []string) {
	timeoutCtx, stopTimeout := context.WithTimeout(ownerCtx, revalidateTimeout)
	defer stopTimeout()
	for _, id := range licenseIDs {
		if ownerCtx.Err() != nil {
			return
		}
		if _, err := u.verify.Execute(timeoutCtx, id); err != nil {
			if ownerCtx.Err() != nil {
				return
			}
			if u.reportError != nil {
				u.reportError(err)
			}
		}
	}
}

func (w *backgroundWork) begin(cancel context.CancelFunc) (uint64, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.isClosed {
		return 0, false
	}
	w.nextID++
	id := w.nextID
	if w.cancels == nil {
		w.cancels = make(map[uint64]context.CancelFunc)
	}
	w.cancels[id] = cancel
	w.running.Add(1)
	return id, true
}

func (w *backgroundWork) end(id uint64, cancel context.CancelFunc) {
	cancel()
	w.mu.Lock()
	delete(w.cancels, id)
	w.mu.Unlock()
	w.running.Done()
}

func (w *backgroundWork) close(ctx context.Context) error {
	w.mu.Lock()
	w.isClosed = true
	cancels := w.cancels
	w.cancels = nil
	w.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	if ctx.Done() == nil {
		w.running.Wait()
		return nil
	}
	finished := make(chan struct{})
	go func() {
		w.running.Wait()
		close(finished)
	}()
	select {
	case <-finished:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
