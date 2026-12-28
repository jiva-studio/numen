// Package priority lets a dictation go before the recordings.
package priority

import (
	"context"
	"sync"
)

// Dictations counts the dictations under way. The zero value has none.
type Dictations struct {
	mu    sync.Mutex
	count int
	ended chan struct{}
}

// StartDictation makes the recordings wait until the returned function is called.
func (d *Dictations) StartDictation() func() {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.count == 0 {
		d.ended = make(chan struct{})
	}
	d.count++
	return sync.OnceFunc(d.endDictation)
}

func (d *Dictations) endDictation() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.count--
	if d.count == 0 {
		close(d.ended)
	}
}

// WaitForDictations returns once no dictation runs.
func (d *Dictations) WaitForDictations(ctx context.Context) error {
	for {
		d.mu.Lock()
		count, ended := d.count, d.ended
		d.mu.Unlock()
		if count == 0 {
			return ctx.Err()
		}
		select {
		case <-ended:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}
