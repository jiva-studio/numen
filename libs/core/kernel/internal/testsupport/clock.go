package testsupport

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/clock"
)

// Epoch is the moment that the clock of a test reports.
func GetEpoch() time.Time { return time.Date(2026, time.March, 2, 12, 0, 0, 0, time.UTC) }

// Machine reads the time of the machine. A test uses it where it compares a
// reading with the modification times of files or measures elapsed time.
func GetMachine() clock.System { return clock.System{} }

// NewClock creates a clock that reports Epoch until it is moved.
func NewClock() *ManualClock {
	return NewClockAt(GetEpoch())
}

// NewClockAt creates a clock that reports start until it is moved.
func NewClockAt(start time.Time) *ManualClock {
	return &ManualClock{now: start}
}

// ManualClock is a clock that reports a configured time and moves only when told. A wait on it ends when
// the clock is moved to or past its end. It is safe for concurrent use.
type ManualClock struct {
	mu      sync.Mutex
	now     time.Time
	waiters []*manualWaiter
}

type manualWaiter struct {
	end   time.Time
	fired chan time.Time
	run   func()
}

// Now gets the configured time.
func (f *ManualClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set moves the clock to t.
func (f *ManualClock) Set(t time.Time) {
	f.mu.Lock()
	f.now = t
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, t)
}

// Advance moves the clock forward by d and gets the new time.
func (f *ManualClock) Advance(d time.Duration) time.Time {
	f.mu.Lock()
	f.now = f.now.Add(d)
	now := f.now
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, now)
	return now
}

// StartTimer returns a channel that receives the time once the clock has moved d past the time it reads now.
func (f *ManualClock) StartTimer(d time.Duration) <-chan time.Time {
	fired := make(chan time.Time, 1)
	f.mu.Lock()
	f.waiters = append(f.waiters, &manualWaiter{end: f.now.Add(d), fired: fired})
	now := f.now
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, now)
	return fired
}

// Schedule runs fn once the clock has moved d past the time it reads now. fn runs in the goroutine that
// moves the clock, after the clock has released its lock, so fn may use the clock; where d is zero or less
// it runs in a goroutine of its own. The returned stop prevents the run and reports whether it did.
func (f *ManualClock) Schedule(d time.Duration, fn func()) func() bool {
	one := &manualWaiter{run: fn}
	f.mu.Lock()
	one.end = f.now.Add(d)
	if d <= 0 {
		f.mu.Unlock()
		go fn()
		return func() bool { return false }
	}
	f.waiters = append(f.waiters, one)
	f.mu.Unlock()
	return func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		before := len(f.waiters)
		f.waiters = slices.DeleteFunc(f.waiters, func(w *manualWaiter) bool { return w == one })
		return len(f.waiters) < before
	}
}

// Wait waits until the clock has moved d past the time it reads now, and returns early with the error of ctx
// where ctx ends first. A d of zero or less returns the error of ctx, as the system clock does.
func (f *ManualClock) Wait(ctx context.Context, d time.Duration) error {
	if d <= 0 || ctx.Err() != nil {
		return ctx.Err()
	}
	fired := f.StartTimer(d)
	select {
	case <-ctx.Done():
		f.drop(fired)
		return ctx.Err()
	case <-fired:
		return nil
	}
}

func (f *ManualClock) drop(fired <-chan time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waiters = slices.DeleteFunc(f.waiters, func(w *manualWaiter) bool { return w.fired == fired })
}

func (f *ManualClock) takeDueWaiters() []*manualWaiter {
	var due []*manualWaiter
	pending := f.waiters[:0]
	for _, one := range f.waiters {
		if one.end.After(f.now) {
			pending = append(pending, one)
			continue
		}
		due = append(due, one)
	}
	clear(f.waiters[len(pending):])
	f.waiters = pending
	return due
}

func fireAll(due []*manualWaiter, now time.Time) {
	for _, one := range due {
		if one.run != nil {
			one.run()
			continue
		}
		one.fired <- now
	}
}
