// Package signincount counts the sign-ins of this device to the sync server that succeeded, and tells when one more does.
package signincount

import "sync"

// Count is the count of the sign-ins that succeeded.
type Count struct {
	mu    sync.Mutex
	count uint64
	next  chan struct{}
}

// NewCount returns a count of no sign-ins.
func NewCount() *Count { return &Count{mu: sync.Mutex{}, count: 0, next: make(chan struct{})} }

// AddSignIn wakes every caller waiting on a count below the new one.
func (c *Count) AddSignIn() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.count++
	close(c.next)
	c.next = make(chan struct{})
}

// CountSignIns returns how many sign-ins succeeded so far.
func (c *Count) CountSignIns() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.count
}

// WatchSignIn returns a channel that closes once more than count sign-ins succeeded.
func (c *Count) WatchSignIn(count uint64) <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.count > count {
		passed := make(chan struct{})
		close(passed)
		return passed
	}
	return c.next
}
