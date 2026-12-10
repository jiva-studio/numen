// Package contact keeps how the last call of this device to the sync server ended, so the status of the sync is
// answered from the device and not by asking the server again.
package contact

import "sync"

// Contact is the outcome of the last sign-in or round of sync that called the server. It is safe for concurrent use.
type Contact struct {
	mu      sync.Mutex
	failure error
}

// New returns a contact with no call made yet.
func New() *Contact { return &Contact{mu: sync.Mutex{}, failure: nil} }

// Record keeps how the last call ended: nil when the server answered.
func (c *Contact) Record(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.failure = err
}

// GetFailure returns the error of the last call, nil when the server answered it or no call was made yet.
func (c *Contact) GetFailure() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failure
}
