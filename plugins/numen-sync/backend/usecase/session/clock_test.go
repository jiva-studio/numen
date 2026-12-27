package session_test

import (
	"context"
	"sync"
	"testing"
	"time"
)

// manualClock is a clock that stands still: a wait ends only with its context.
type manualClock struct {
	mu      sync.Mutex
	now     time.Time
	waited  []time.Duration
	arrived chan struct{}
}

func newManualClock(now time.Time) *manualClock {
	return &manualClock{now: now, arrived: make(chan struct{}, 64)}
}

func (c *manualClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *manualClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.waited = append(c.waited, d)
	c.mu.Unlock()
	c.arrived <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

func (c *manualClock) awaitWait(t *testing.T) time.Duration {
	t.Helper()
	select {
	case <-c.arrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the use case started no wait")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.waited[len(c.waited)-1]
}
