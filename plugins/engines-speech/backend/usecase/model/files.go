// Package model finds the files of the models, has the missing ones downloaded, and keeps the model in use open.
package model

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
)

// ErrMissing is a model that is not on this device yet. Its download runs.
var ErrMissing = errors.New("the speech model is downloading")

// lookupTime is how long the host may take to answer with a file it holds. A longer answer is a download.
const lookupTime = 500 * time.Millisecond

// FetchFile returns the path of the file the manifest declares under the id, and downloads it first where it is missing.
type FetchFile func(ctx context.Context, id string) (string, error)

// Files asks the host for the files of the models.
type Files struct {
	fetch     FetchFile
	clock     ports.Clock
	closing   chan struct{}
	closeOnce sync.Once

	mu      sync.Mutex
	fetches map[string]*fetch
	wg      sync.WaitGroup
}

type fetch struct {
	done chan struct{}
	path string
	err  error
}

// NewFiles returns the files fetch returns. Close ends the downloads.
func NewFiles(fetchFile FetchFile, clock ports.Clock) *Files {
	return &Files{
		fetch: fetchFile, clock: clock, closing: make(chan struct{}), closeOnce: sync.Once{},
		mu: sync.Mutex{}, fetches: map[string]*fetch{}, wg: sync.WaitGroup{},
	}
}

// Find returns the paths of the files in the order of the ids. Where one is not on this device its download goes on in
// the background and Find returns ErrMissing.
func (f *Files) Find(ctx context.Context, ids ...string) ([]string, error) {
	running := f.startFetches(ctx, ids)
	timeout := f.clock.StartTimer(lookupTime)
	for _, one := range running {
		select {
		case <-one.done:
		case <-timeout:
			return nil, ErrMissing
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return getPaths(running)
}

// Wait returns the paths of the files in the order of the ids once all are on this device.
func (f *Files) Wait(ctx context.Context, ids ...string) ([]string, error) {
	running := f.startFetches(ctx, ids)
	for _, one := range running {
		select {
		case <-one.done:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return getPaths(running)
}

// Close ends the downloads and waits for them.
func (f *Files) Close() {
	f.closeOnce.Do(func() { close(f.closing) })
	f.wg.Wait()
}

func getPaths(ended []*fetch) ([]string, error) {
	paths := make([]string, 0, len(ended))
	for _, one := range ended {
		if one.err != nil {
			return nil, errors.Join(ErrMissing, one.err)
		}
		paths = append(paths, one.path)
	}
	return paths, nil
}

func (f *Files) startFetches(ctx context.Context, ids []string) []*fetch {
	running := make([]*fetch, 0, len(ids))
	for _, id := range ids {
		running = append(running, f.startFetch(ctx, id))
	}
	return running
}

// startFetch asks the host for the file unless a call for it runs. The call goes on after ctx ends, until Close. The host knows whether the file is still there, so
// the path of an earlier call is not kept.
func (f *Files) startFetch(ctx context.Context, id string) *fetch {
	f.mu.Lock()
	defer f.mu.Unlock()
	if one, isRunning := f.fetches[id]; isRunning {
		return one
	}
	one := &fetch{done: make(chan struct{}), path: "", err: nil}
	f.fetches[id] = one
	f.wg.Go(func() {
		fetchCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
		defer cancel()
		go func() {
			select {
			case <-f.closing:
				cancel()
			case <-fetchCtx.Done():
			}
		}()
		one.path, one.err = f.fetch(fetchCtx, id)
		if one.err != nil {
			one.err = fmt.Errorf("fetch the speech model %s: %w", id, one.err)
		}
		f.mu.Lock()
		delete(f.fetches, id)
		f.mu.Unlock()
		close(one.done)
	})
	return one
}
