package server

import (
	"errors"
	"slices"
	"sync"
)

// closers holds the functions a server runs when it stops and runs them once, last added first.
type closers struct {
	once sync.Once
	fns  []func() error
	err  error
}

func (c *closers) add(fn func() error) {
	c.fns = append(c.fns, fn)
}

func (c *closers) close() error {
	c.once.Do(func() {
		for _, fn := range slices.Backward(c.fns) {
			c.err = errors.Join(c.err, fn())
		}
	})
	return c.err
}
