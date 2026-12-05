package acpclient

import (
	"sync"
	"sync/atomic"
)

// programEnd ends the program of a session once, whichever of the ends comes first, and keeps the error of it.
type programEnd struct {
	once      sync.Once
	err       error
	isStopped atomic.Bool
}

func (e *programEnd) run(closeProgram func() error) {
	e.once.Do(func() {
		e.isStopped.Store(true)
		e.err = closeProgram()
	})
}
