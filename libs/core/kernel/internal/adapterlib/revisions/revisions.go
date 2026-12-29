// Package revisions counts the changes of things by their key and tells who waits for the next one.
package revisions

import "sync"

// Counter counts the changes of each key.
type Counter[K comparable] struct {
	mu        sync.Mutex
	revisions map[K]uint64
	changed   chan struct{}
}

// NewCounter returns a counter with no change yet.
func NewCounter[K comparable]() *Counter[K] {
	return &Counter[K]{revisions: map[K]uint64{}, changed: make(chan struct{})}
}

// Report counts a change of the key.
func (c *Counter[K]) Report(key K) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.revisions[key]++
	close(c.changed)
	c.changed = make(chan struct{})
}

// GetRevision returns the count of the key and a channel that closes at the next change of any key.
func (c *Counter[K]) GetRevision(key K) (uint64, <-chan struct{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.revisions[key], c.changed
}
