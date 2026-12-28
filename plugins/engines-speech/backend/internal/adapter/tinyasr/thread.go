package tinyasr

import "runtime"

// thread runs the native calls of one recognition on one thread of the system, bound to the fast cores where the system
// lets a program choose them. The worker threads the library starts from it are bound to the same cores.
type thread struct {
	calls chan func()
}

func startThread() *thread {
	t := &thread{calls: make(chan func())}
	go func() {
		// The thread is never unlocked, so it ends with this goroutine and its cores bind nothing else.
		runtime.LockOSThread()
		bindToFastCores()
		for call := range t.calls {
			call()
		}
	}()
	return t
}

func (t *thread) run(call func()) {
	done := make(chan struct{})
	t.calls <- func() {
		defer close(done)
		call()
	}
	<-done
}

func (t *thread) stop() { close(t.calls) }
