// Package clock provides the time source plugins receive through their
// constructors: a system clock for the plugin entry point. Tests take the
// settable clock of clocktest.
package clock

import "time"

// System reads the time of the machine. The plugin entry point passes it to
// the packages it constructs.
type System struct{}

// Now gets the current wall-clock time. A plugin may take this clock or
// declare its own; TestTheTypeCheckedWorkspaceObeysItsRules/TheMachineClockIsReadOnlyByAClockPortImplementation
// accepts a read of the machine clock only inside a method that implements a
// clock port.
func (System) Now() time.Time {
	return time.Now()
}

// StartTimer returns a channel that receives the time once d has passed. A plugin takes this timer or
// declares its own port for it.
func (System) StartTimer(d time.Duration) <-chan time.Time {
	return time.After(d)
}

// Schedule runs fn in its own goroutine once d has passed. The returned stop prevents the run and reports
// whether it did; it reports false where fn has been started already.
func (System) Schedule(d time.Duration, fn func()) func() bool {
	return time.AfterFunc(d, fn).Stop
}
