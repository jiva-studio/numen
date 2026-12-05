package testsupport

import (
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/entropy"
)

// NewEntropy creates an entropy source that returns the same bytes on every run, so the identifier a use case
// mints in a test can be asserted.
func NewEntropy() *CountingEntropy {
	return &CountingEntropy{}
}

// CountingEntropy fills a buffer with a running count of the bytes it has handed out. It is safe for
// concurrent use.
type CountingEntropy struct {
	mu   sync.Mutex
	next byte
}

// Read fills p with consecutive byte values.
func (e *CountingEntropy) Read(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i := range p {
		e.next++
		p[i] = e.next
	}
	return len(p), nil
}

// GetMachineEntropy reads the random source of the machine. A test uses it where it needs keys that differ
// between the devices it creates.
func GetMachineEntropy() entropy.System { return entropy.System{} }
