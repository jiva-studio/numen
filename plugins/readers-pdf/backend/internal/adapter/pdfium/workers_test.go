package pdfium

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/klippa-app/go-pdfium"
	"github.com/klippa-app/go-pdfium/webassembly"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
)

func newTestWorkers() *Workers {
	return NewWorkers(Options{Report: ReportError, CompilationCache: nil, StartTimer: nil, Workers: 0, IdleWorkers: 0})
}

func TestCompilationUsesTheGrantedCacheDirectory(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(cache.EnvCacheDir, dir)
	compilation := newCompilationCache()
	if compilation == nil {
		t.Fatal("the plugin did not create a compilation cache")
	}
	if err := compilation.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "wazero")); err != nil {
		t.Errorf("the granted cache directory has no compiled module folder: %v", err)
	}
	t.Setenv(cache.EnvCacheDir, "")
	compilation = newCompilationCache()
	if compilation == nil {
		t.Fatal("the plugin did not create a memory cache without a directory")
	}
	if err := compilation.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestNewWorkersWarmUpBeforeTheFirstDocument(t *testing.T) {
	t.Setenv(cache.EnvCacheDir, t.TempDir())
	warmed := make(chan struct{})
	workers := New(func(time.Duration, func()) Timer {
		close(warmed)
		return &recordingTimer{}
	})
	if workers == nil {
		t.Fatal("New returned no workers")
	}
	select {
	case <-warmed:
	case <-time.After(30 * time.Second):
		t.Fatal("the warm-up worker did not return to the pool")
	}
	closeAndCheck(t, workers)
	if err := workers.pool.compilation.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestWarmWorkersReportsOneFailedStartup(t *testing.T) {
	workers := newTestWorkers()
	failure := errors.New("pool startup failed")
	workers.pool.startPool = func(webassembly.Config) (pdfium.Pool, error) { return nil, failure }
	reports := 0
	workers.pool.report = func(what string, err error) {
		if what != "start the warm-up worker" || !errors.Is(err, failure) {
			t.Errorf("reported %s: %v, want the startup error", what, err)
		}
		reports++
	}
	workers.WarmWorkers()
	workers.WarmWorkers()
	if workers.GetWorkers() < 1 {
		t.Error("the pool lost its worker limit after warm-up")
	}
	if reports != 1 {
		t.Errorf("reported %d failures, want one", reports)
	}
}

type failedWorker struct {
	pdfium.Pdfium
	err error
}

func (w failedWorker) Close() error { return w.err }

type failedPool struct {
	pdfium.Pool
	err error
}

func (p failedPool) GetInstance(time.Duration) (pdfium.Pdfium, error) {
	return failedWorker{err: p.err}, nil
}

func (p failedPool) Close() error { return p.err }

func TestCloseClearsTheStalePoolWhileADocumentIsOpen(t *testing.T) {
	workers := newTestWorkers()
	workers.pool.startPool = func(webassembly.Config) (pdfium.Pool, error) {
		return failedPool{}, nil
	}
	worker, err := workers.pool.getWorker()
	if err != nil {
		t.Fatal(err)
	}
	workers.SetWorkers(1, 0)
	if !workers.pool.isStale {
		t.Fatal("changing the worker count left the open pool current")
	}
	if err := workers.Close(); err != nil {
		t.Fatal(err)
	}
	if workers.pool.isStale || workers.pool.pool != nil {
		t.Error("Close kept the previous pool or its stale state")
	}
	if err := workers.pool.putWorker(worker); err != nil {
		t.Fatal(err)
	}
}

func TestWarmWorkersReportsFailureToReleaseTheWorker(t *testing.T) {
	workers := newTestWorkers()
	failure := errors.New("worker release failed")
	workers.pool.startPool = func(webassembly.Config) (pdfium.Pool, error) {
		return failedPool{err: failure}, nil
	}
	var reported error
	workers.pool.report = func(_ string, err error) { reported = err }
	workers.WarmWorkers()
	if !errors.Is(reported, failure) {
		t.Errorf("reported %v, want the worker release failure", reported)
	}
	if err := workers.Close(); !errors.Is(err, failure) {
		t.Errorf("Close = %v, want the pool close failure", err)
	}
}

func TestConfigureSizesTheWorkersToTheProfile(t *testing.T) {
	for _, c := range []struct {
		profile performance.Profile
		threads string
		nice    string
		want    int
	}{
		{performance.Eco, "1", "19", 1},
		{performance.Low, "2", "15", 2},
		{performance.Balanced, "4", "10", 4},
		{performance.High, "6", "5", 6},
		{performance.Maximum, "8", "0", 8},
	} {
		workers := newTestWorkers()
		Configure(workers, map[string]string{
			performance.ProfileKey: string(c.profile),
			performance.ThreadsKey: c.threads,
			performance.NiceKey:    c.nice,
		})
		if got := workers.GetWorkers(); got != c.want {
			t.Errorf("%s with %s threads runs %d workers, want %d", c.profile, c.threads, got, c.want)
		}
	}
}

func TestConfigureWithoutLimitsRunsOneWorker(t *testing.T) {
	workers := newTestWorkers()
	Configure(workers, map[string]string{})
	if got := workers.GetWorkers(); got != 1 {
		t.Errorf("no limits run %d workers, want 1", got)
	}
}
