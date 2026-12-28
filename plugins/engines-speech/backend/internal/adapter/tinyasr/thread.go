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
		// The thread is given back, never ended: Go ends a thread with all signals blocked, and on Android a thread that
		// called Java runs Java code while it ends, where the runtime of Java needs SIGSEGV.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		unbind := bindToFastCores()
		defer unbind()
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
