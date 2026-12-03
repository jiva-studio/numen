// Package clock reads the day and runs the timers of the system clock.
package clock

import "time"

// System is the clock of the machine the plugin runs on.
type System struct{}

// Now returns the time of the machine.
func (System) Now() time.Time {
	return time.Now()
}

// StartTimer runs fn once after delay and returns what cancels it.
func (System) StartTimer(delay time.Duration, fn func()) func() {
	timer := time.AfterFunc(delay, fn)
	return func() { timer.Stop() }
}
