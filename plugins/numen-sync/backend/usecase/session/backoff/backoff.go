// Package backoff waits between the sign-ins that fail, and shortens the wait when the server answers calls again.
package backoff

import (
	"context"
	"errors"
	"sync"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

const earlyRetryDistance = 5 * time.Second

// Backoff keeps why the last sign-in failed and waits before the next one. A failure to reach the server lets EndEarly
// shorten the wait, to earlyRetryDistance after the failure at the least. Wait is for one caller at a time; the other
// methods are safe for concurrent use.
type Backoff struct {
	clock    ports.Clock
	answered chan struct{}

	mu      sync.Mutex
	failure error
	end     time.Time
}

// New returns a backoff with no failure that waits on the clock.
func New(clock ports.Clock) *Backoff {
	return &Backoff{clock: clock, answered: make(chan struct{}), mu: sync.Mutex{}, failure: nil, end: time.Time{}}
}

// SetFailure keeps why the last sign-in failed, nil after one that succeeded.
func (b *Backoff) SetFailure(err error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.failure = err
	if err == nil {
		b.end = time.Time{}
	}
}

// GetFailure returns why the last sign-in failed, nil after one that succeeded.
func (b *Backoff) GetFailure() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.failure
}

// EndEarly shortens the Wait that runs when the last sign-in could not reach the server, and does nothing otherwise.
func (b *Backoff) EndEarly() {
	if !errors.Is(b.GetFailure(), domain.ErrUnreachable) {
		return
	}
	select {
	case b.answered <- struct{}{}:
	default:
	}
}

// GetRest returns what is left of a wait EndEarly shortened when the sign-in after it could not reach the server either,
// and zero otherwise. Waiting it out keeps the end the backoff had.
func (b *Backoff) GetRest() time.Duration {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.end.IsZero() || !errors.Is(b.failure, domain.ErrUnreachable) {
		return 0
	}
	return max(b.end.Sub(b.clock.Now()), 0)
}

// Wait returns after wait, sooner after EndEarly, or with the error of ctx when it ends first.
func (b *Backoff) Wait(ctx context.Context, wait time.Duration) error {
	failedAt := b.clock.Now()
	b.setEnd(time.Time{})
	waitCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	ended := make(chan error, 1)
	go func() { ended <- b.clock.Wait(waitCtx, wait) }()
	select {
	case err := <-ended:
		return err
	case <-b.answered:
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	b.setEnd(failedAt.Add(wait))
	return b.clock.Wait(ctx, failedAt.Add(min(earlyRetryDistance, wait)).Sub(b.clock.Now()))
}

func (b *Backoff) setEnd(end time.Time) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.end = end
}
