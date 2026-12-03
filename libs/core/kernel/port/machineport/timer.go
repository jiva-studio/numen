package machineport

import (
	"context"
	"time"
)

// Timer waits for the machine's time to pass. A scenario whose behavior depends on a wait, a quiet period
// or a timeout receives a Timer, and the composition root binds it to the machine's clock, so a test moves
// the time and the timer fires.
type Timer interface {
	// StartTimer returns a channel that receives the time once d has passed.
	StartTimer(d time.Duration) <-chan time.Time
	// Wait waits for d and returns the error of ctx where ctx ends first.
	Wait(ctx context.Context, d time.Duration) error
	// Schedule runs fn in its own goroutine once d has passed. The returned stop prevents the run and
	// reports whether it did; it reports false where fn has been started already.
	Schedule(d time.Duration, fn func()) (stop func() bool)
}
