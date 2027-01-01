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

	mu       sync.Mutex
	fetches  map[string]*fetch
	failures map[string]error
	pending  map[string]*download
	wg       sync.WaitGroup
}

type fetch struct {
	done     chan struct{}
	path     string
	err      error
	previous error
}

// NewFiles returns the files fetch returns. Close ends the downloads.
func NewFiles(fetchFile FetchFile, clock ports.Clock) *Files {
	return &Files{
		fetch: fetchFile, clock: clock, closing: make(chan struct{}), closeOnce: sync.Once{},
		mu: sync.Mutex{}, fetches: map[string]*fetch{}, failures: map[string]error{}, pending: map[string]*download{}, wg: sync.WaitGroup{},
	}
}

// Find returns the files in order, ErrModelMissing while downloading or ErrNoModel after a failed download.
func (f *Files) Find(ctx context.Context, ids ...string) ([]string, error) {
	return waitForFiles(ctx, f.startFetches(ctx, ids), f.clock.StartTimer(lookupTime))
}

// Wait returns the paths of the files in the order of the ids once all are on this device.
func (f *Files) Wait(ctx context.Context, ids ...string) ([]string, error) {
	return waitForFiles(ctx, f.startFetches(ctx, ids), nil)
}

func waitForFiles(ctx context.Context, running []*fetch, timeout <-chan time.Time) ([]string, error) {
	for _, one := range running {
		select {
		case <-one.done:
		case <-timeout:
			return getPaths(ctx, running)
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return getPaths(ctx, running)
}

// Close ends the downloads and waits for them.
func (f *Files) Close() {
	f.mu.Lock()
	f.closeOnce.Do(func() { close(f.closing) })
	f.mu.Unlock()
	f.wg.Wait()
}

func getPaths(ctx context.Context, running []*fetch) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	paths := make([]string, 0, len(running))
	var previous error
	for _, one := range running {
		select {
		case <-one.done:
			if one.err != nil {
				return nil, one.err
			}
			paths = append(paths, one.path)
		default:
			if previous == nil {
				previous = one.previous
			}
		}
	}
	if previous != nil {
		return nil, previous
	}
	if len(paths) < len(running) {
		return nil, ports.ErrModelMissing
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

func (f *Files) startFetch(ctx context.Context, id string) *fetch {
	f.mu.Lock()
	defer f.mu.Unlock()
	select {
	case <-f.closing:
		done := make(chan struct{})
		close(done)
		return &fetch{done: done, path: "", err: context.Canceled, previous: nil}
	default:
	}
	// The host knows whether a file is still there, so the path of an earlier call is not kept.
	if one, isRunning := f.fetches[id]; isRunning {
		return one
	}
	one := &fetch{done: make(chan struct{}), path: "", err: nil, previous: f.failures[id]}
	f.fetches[id] = one
	f.wg.Go(func() {
		fetchCtx, cancel := f.withClosing(ctx)
		defer cancel()
		one.path, one.err = f.fetch(fetchCtx, id)
		if one.err != nil && !errors.Is(one.err, context.Canceled) {
			one.err = fmt.Errorf("fetch the speech model %s: %w: %w", id, ports.ErrNoModel, one.err)
		}
		f.mu.Lock()
		delete(f.fetches, id)
		if one.err == nil {
			delete(f.failures, id)
			f.notifyDownload(id)
		} else if errors.Is(one.err, ports.ErrNoModel) {
			f.failures[id] = one.err
		}
		close(one.done)
		f.mu.Unlock()
	})
	return one
}

func (f *Files) withClosing(parent context.Context) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(context.WithoutCancel(parent))
	go func() {
		select {
		case <-f.closing:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}
