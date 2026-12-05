package acpclient

import (
	"sync"
	"sync/atomic"
)

// programEnd ends the program of a session once, whichever of the ends comes first, and keeps the error of it.
type programEnd interface {
	run(closeProgram func() error)
	getError() error
	isEnded() bool
}

type endLatch struct {
	once      sync.Once
	err       error
	isStopped atomic.Bool
}

func (e *endLatch) run(closeProgram func() error) {
	e.once.Do(func() {
		e.isStopped.Store(true)
		e.err = closeProgram()
	})
}

func (e *endLatch) getError() error { return e.err }

func (e *endLatch) isEnded() bool { return e.isStopped.Load() }
