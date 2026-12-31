package reranking

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/plugins/engines-reranking/backend/ports"
)

// errSlotClosed is the error of Acquire after Close.
var errSlotClosed = errors.New("the model slot is closed")

// errNotLoaded is the error of Acquire when the load of its model failed.
var errNotLoaded = errors.New("the model did not load")

// closer is a loaded model that the slot closes when another model replaces it or the slot closes.
type closer interface {
	Close() error
}

// loadedModel is a model and the calls that use it.
type loadedModel[M closer] struct {
	key   string
	model M
	calls sync.WaitGroup
}

// modelLoad is a load in progress. err is set before done closes.
type modelLoad struct {
	key  string
	done chan struct{}
	err  error
}

// modelSlot keeps one model loaded and runs one load at a time. A load runs past the call that started it,
// until it ends or the slot closes.
type modelSlot[M closer] struct {
	report func(what string, err error)

	mu       sync.Mutex
	loaded   *loadedModel[M]
	loading  *modelLoad
	isClosed bool
	stop     context.CancelFunc
}

func newModelSlot[M closer](report func(what string, err error)) *modelSlot[M] {
	return &modelSlot[M]{report: report, mu: sync.Mutex{}, loaded: nil, loading: nil, isClosed: false, stop: nil}
}

// Acquire returns the model of key, loading it with open when the slot holds another one, and the function
// that ends the use of the model. A model stays open until every use of it has ended.
func (s *modelSlot[M]) Acquire(ctx context.Context, key string, open func(ctx context.Context) (M, error)) (M, func(), error) {
	var none M
	for {
		s.mu.Lock()
		if s.isClosed {
			s.mu.Unlock()
			// gomutants:disable-next-line RETURN_ZERO reason="none is the zero value of M, identical to *new(M)."
			return none, nil, errSlotClosed
		}
		if s.loaded != nil && s.loaded.key == key {
			loaded := s.loaded
			loaded.calls.Add(1)
			s.mu.Unlock()
			return loaded.model, loaded.calls.Done, nil
		}
		load := s.loading
		if load == nil {
			load = s.startLoad(ctx, key, open)
		}
		s.mu.Unlock()

		select {
		case <-ctx.Done():
			// gomutants:disable-next-line RETURN_ZERO reason="none is the zero value of M, identical to *new(M)."
			return none, nil, ctx.Err()
		case <-load.done:
		}
		if load.key == key && load.err != nil {
			// gomutants:disable-next-line RETURN_ZERO reason="none is the zero value of M, identical to *new(M)."
			return none, nil, errNotLoaded
		}
	}
}

func (s *modelSlot[M]) startLoad(ctx context.Context, key string, open func(ctx context.Context) (M, error)) *modelLoad {
	// The caller holds s.mu.
	load := &modelLoad{key: key, done: make(chan struct{}), err: nil}
	previous := s.loaded
	s.loaded = nil
	s.loading = load
	loadCtx, stop := context.WithCancel(context.WithoutCancel(ctx))
	s.stop = stop
	go func() {
		defer stop()
		s.closeModel(previous)
		model, err := open(loadCtx)
		s.mu.Lock()
		defer s.mu.Unlock()
		load.err = err
		if err == nil {
			s.loaded = &loadedModel[M]{key: key, model: model, calls: sync.WaitGroup{}}
		}
		s.loading = nil
		close(load.done)
	}()
	return load
}

func (s *modelSlot[M]) closeModel(loaded *loadedModel[M]) {
	if loaded == nil {
		return
	}
	loaded.calls.Wait()
	if err := loaded.model.Close(); err != nil {
		s.report("close the model", err)
	}
}

// Close stops a load in progress, waits for the uses of the loaded model to end and closes it.
func (s *modelSlot[M]) Close() error {
	s.mu.Lock()
	s.isClosed = true
	load := s.loading
	if s.stop != nil {
		s.stop()
	}
	s.mu.Unlock()
	if load != nil {
		<-load.done
	}
	s.mu.Lock()
	loaded := s.loaded
	s.loaded = nil
	s.mu.Unlock()
	if loaded == nil {
		return nil
	}
	loaded.calls.Wait()
	return loaded.model.Close()
}

// scorerSlot is the model the reranker keeps loaded.
type scorerSlot interface {
	Acquire(ctx context.Context, key string, open func(ctx context.Context) (ports.Scorer, error)) (ports.Scorer, func(), error)
	Close() error
}
