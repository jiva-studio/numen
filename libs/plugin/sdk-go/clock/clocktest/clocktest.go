// Package clocktest holds the clock plugin tests set and move by hand.
package clocktest

import (
	"slices"
	"sync"
	"time"
)

// Fake is a clock that reports the time Set gave it, the zero time before, and moves only when told. A
// timer on it fires when the clock is moved to or past its end. It is safe for concurrent use.
type Fake struct {
	mu      sync.Mutex
	now     time.Time
	waiters []*waiter
}

type waiter struct {
	end   time.Time
	fired chan time.Time
	run   func()
}

// Now gets the configured time.
func (f *Fake) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

// Set moves the clock to t.
func (f *Fake) Set(t time.Time) {
	f.mu.Lock()
	f.now = t
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, t)
}

// Advance moves the clock forward by d and gets the new time.
func (f *Fake) Advance(d time.Duration) time.Time {
	f.mu.Lock()
	f.now = f.now.Add(d)
	now := f.now
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, now)
	return now
}

// StartTimer returns a channel that receives the time once the clock has moved d past the time it reads now.
func (f *Fake) StartTimer(d time.Duration) <-chan time.Time {
	fired := make(chan time.Time, 1)
	f.mu.Lock()
	f.waiters = append(f.waiters, &waiter{end: f.now.Add(d), fired: fired, run: nil})
	now := f.now
	due := f.takeDueWaiters()
	f.mu.Unlock()
	fireAll(due, now)
	return fired
}

// Schedule runs fn once the clock has moved d past the time it reads now. fn runs in the goroutine that
// moves the clock, after the clock has released its lock, so fn may use the clock; where d is zero or less
// it runs in a goroutine of its own. The returned stop prevents the run and reports whether it did.
func (f *Fake) Schedule(d time.Duration, fn func()) func() bool {
	if d <= 0 {
		go fn()
		return func() bool { return false }
	}
	one := &waiter{end: time.Time{}, fired: nil, run: fn}
	f.mu.Lock()
	one.end = f.now.Add(d)
	f.waiters = append(f.waiters, one)
	f.mu.Unlock()
	return func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		before := len(f.waiters)
		f.waiters = slices.DeleteFunc(f.waiters, func(w *waiter) bool { return w == one })
		return len(f.waiters) < before
	}
}

func (f *Fake) takeDueWaiters() []*waiter {
	var due []*waiter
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

func fireAll(due []*waiter, now time.Time) {
	for _, one := range due {
		if one.run != nil {
			one.run()
			continue
		}
		one.fired <- now
	}
}
