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
	if reports != 1 {
		t.Errorf("reported %d failures, want one", reports)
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
