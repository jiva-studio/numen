package vaulttest

import (
	"context"
	"sync"
)

// calls holds the errors the calls of a stub return. The error in all is of every call to a vault the host does not have.
type calls struct {
	mu   sync.Mutex
	errs map[string]error
	all  error
}

func newCalls(all error) *calls {
	return &calls{mu: sync.Mutex{}, errs: map[string]error{}, all: all}
}

func (c *calls) fail(name string, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.errs[name] = err
}

func (c *calls) check(ctx context.Context, name string) error {
	if err := c.checkCall(ctx, name); err != nil {
		return err
	}
	return c.all
}

func (c *calls) checkCall(ctx context.Context, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.errs[name]
}
