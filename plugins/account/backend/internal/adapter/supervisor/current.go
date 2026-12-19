package supervisor

import "sync"

// Current holds the value of the work the supervisor started last, for the calls that come while it runs.
type Current[T comparable] struct {
	mu    sync.Mutex
	value T
}

// NewCurrent returns a holder of no value.
func NewCurrent[T comparable]() *Current[T] { return &Current[T]{mu: sync.Mutex{}, value: *new(T)} }

// Get returns the value held, or the zero value when no work runs.
func (c *Current[T]) Get() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

// Set holds value.
func (c *Current[T]) Set(value T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.value = value
}

// Clear drops value when it is still the one held, so the end of an older work never drops a newer one.
func (c *Current[T]) Clear(value T) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var zero T
	if c.value == value {
		c.value = zero
	}
}
