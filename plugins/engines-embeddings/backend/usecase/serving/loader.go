package serving

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/jiva-studio/numen/plugins/engines-embeddings/backend/ports"
)

// loaderPorts is what the loader asks of the machine. Opened runs once for each loaded model, with the
// lock held.
type loaderPorts[S any] struct {
	Open         func(ctx context.Context, spec S) (ports.Embedder, error)
	Report       func(what string, err error)
	NotifyOpened func(emb ports.Embedder)
}

// modelLoader holds the loaded model and the load in progress. It shares the lock of its owner: the owner
// holds the lock around ResetLocked, IsLoaded and IsOpening, and the loader takes it in the other
// calls.
type modelLoader[S any] struct {
	lock     sync.Locker
	ports    loaderPorts[S]
	embedder ports.Embedder
	opening  *modelLoad
	isClosed bool
}

// modelLoad is one load of the model, which runs on its own goroutine so that a download holds no lock
// a call of the host takes.
type modelLoad struct {
	ready     chan struct{}
	cancel    context.CancelFunc
	emb       ports.Embedder
	err       error
	isAwaited bool
	late      ports.Embedder
}

// errSuperseded ends an opening whose model the settings changed while it ran.
var errSuperseded = errors.New("the model was changed while it opened")

func newModelLoader[S any](lock sync.Locker, ports loaderPorts[S]) *modelLoader[S] {
	return &modelLoader[S]{lock: lock, ports: ports, embedder: nil, opening: nil, isClosed: false}
}

// Get returns the loaded model. A call that finds none starts the load with start, which runs with
// the lock held, and waits for it; a call that finds a load in progress waits for that one. A load
// outlives the call that started it. A closed loader starts no load and returns ports.ErrClosed.
func (l *modelLoader[S]) Get(ctx context.Context, start func() S) (ports.Embedder, error) {
	for {
		emb, err := l.wait(ctx, start)
		if !errors.Is(err, errSuperseded) {
			return emb, err
		}
	}
}

func (l *modelLoader[S]) wait(ctx context.Context, start func() S) (ports.Embedder, error) {
	l.lock.Lock()
	if l.isClosed {
		l.lock.Unlock()
		return nil, ports.ErrClosed
	}
	if l.embedder != nil {
		emb := l.embedder
		l.lock.Unlock()
		return emb, nil
	}
	op := l.opening
	if op == nil {
		op = l.begin(ctx, start())
	}
	l.lock.Unlock()

	select {
	case <-op.ready:
		return op.emb, op.err
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (l *modelLoader[S]) begin(caller context.Context, start S) *modelLoad {
	// The load outlives the call that started it, and ends with the settings or the plugin.
	ctx, cancel := context.WithCancel(context.WithoutCancel(caller))
	op := &modelLoad{ready: make(chan struct{}), cancel: cancel, emb: nil, err: nil, isAwaited: false, late: nil}
	l.opening = op
	go func() {
		defer cancel()
		emb, err := l.ports.Open(ctx, start)
		l.finish(op, emb, err)
	}()
	return op
}

func (l *modelLoader[S]) finish(op *modelLoad, emb ports.Embedder, err error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	defer close(op.ready)

	if l.opening != op {
		op.err = errSuperseded
		switch {
		case err != nil:
		case op.isAwaited:
			op.late = emb
		default:
			l.closeInBackground(emb)
		}
		return
	}
	l.opening = nil
	if err != nil {
		op.err = fmt.Errorf("opening onnx embedding engine: %w", err)
		return
	}
	l.embedder = emb
	l.ports.NotifyOpened(emb)
	op.emb = emb
}

// ResetLocked ends the load in progress and closes the loaded model in the background, so that the
// next Get loads a model again.
func (l *modelLoader[S]) ResetLocked() {
	l.retireOpening()
	if l.embedder != nil {
		l.closeInBackground(l.embedder)
		l.embedder = nil
	}
}

// IsLoaded returns whether a model is loaded.
func (l *modelLoader[S]) IsLoaded() bool {
	return l.embedder != nil
}

// IsOpening returns whether a load is in progress.
func (l *modelLoader[S]) IsOpening() bool {
	return l.opening != nil
}

// Close ends the load in progress and closes the loaded model, and returns the error of the close. It
// waits without the lock for the load it ended, since the load takes the lock to finish, and closes the
// model that load opened late.
func (l *modelLoader[S]) Close() error {
	l.lock.Lock()
	l.isClosed = true
	op := l.opening
	if op != nil {
		op.isAwaited = true
	}
	l.retireOpening()
	var err error
	if l.embedder != nil {
		err = l.embedder.Close()
		l.embedder = nil
	}
	l.lock.Unlock()

	if op == nil {
		return err
	}
	<-op.ready
	if op.late != nil {
		err = errors.Join(err, op.late.Close())
	}
	return err
}

func (l *modelLoader[S]) retireOpening() {
	if l.opening != nil {
		l.opening.cancel()
		l.opening = nil
	}
}

func (l *modelLoader[S]) closeInBackground(emb ports.Embedder) {
	go func() {
		// gomutants:disable-next-line BRANCH_IF reason="stderr log on background close error has no side effect"
		if err := emb.Close(); err != nil {
			l.ports.Report("close the embedder", err)
		}
	}()
}
