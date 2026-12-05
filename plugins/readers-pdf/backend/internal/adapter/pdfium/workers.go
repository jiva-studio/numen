package pdfium

import (
	"fmt"
	"os"
	"time"

	"github.com/tetratelabs/wazero"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/cache"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/performance"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/wasm"
)

// ReportError writes a background failure of the plugin to standard error.
func ReportError(what string, err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "readers-pdf: %s: %v\n", what, err)
	}
}

func newCompilationCache() wazero.CompilationCache {
	dir, err := cache.GetPluginDir()
	// gomutants:disable-next-line BRANCH_IF reason="missing plugin cache directory falls back to in-memory compilation cache"
	if err != nil {
		return wasm.NewCompilationCache("")
	}
	return wasm.NewCompilationCache(dir)
}

// New starts as many workers as the fallback performance limits allow threads and warms them up,
// keeping every returned worker alive. afterFunc sets the timers that release idle workers.
func New(afterFunc func(time.Duration, func()) Timer) *Workers {
	threads := performance.Read(nil).Threads
	workers := NewWorkers(Options{
		Report: ReportError,
		// gomutants:disable-next-line STATEMENT_REMOVE reason="production workers share the plugin compilation cache"
		CompilationCache: newCompilationCache(),
		StartTimer:       afterFunc,
		Workers:          threads,
		IdleWorkers:      threads,
	})
	go workers.WarmWorkers()
	return workers
}

// Configure sizes the workers, and the returned workers kept alive, to the threads the performance
// limits in the values of a Configure call allow.
func Configure(workers *Workers, values map[string]string) {
	threads := performance.Read(values).Threads
	workers.SetWorkers(threads, threads)
}

// Workers reads PDF documents on a pool of PDFium workers. A worker holds one document at a time.
type Workers struct {
	pool *workerPool
}

// SetWorkers sets the most workers the pool runs and how many returned workers it keeps alive. A
// pool that runs keeps its size while a document is open on it: it is closed once none is, and the
// next document starts a pool of the new size.
func (w *Workers) SetWorkers(workers, idle int) { w.pool.setWorkers(workers, idle) }

// GetWorkers is the worker count the pool starts with, or has started with.
func (w *Workers) GetWorkers() int { return w.pool.getWorkers() }

// WarmWorkers starts the pool and keeps at least one worker ready to serve requests.
func (w *Workers) WarmWorkers() { w.pool.warm() }

// Close closes the pool and every worker in it, whether or not a document is open on it. A later
// document starts a new pool.
func (w *Workers) Close() error { return w.pool.close() }
