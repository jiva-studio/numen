// Package lock provides the write lock that orders note writes across use cases.
package lock

import "sync"

// New returns an unlocked mutex as a sync.Locker.
func New() sync.Locker {
	return &sync.Mutex{}
}
