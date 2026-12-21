// Package clock reads the time of this machine.
package clock

import "time"

// System is the clock of this machine.
type System struct{}

// Now returns the time of this machine.
func (System) Now() time.Time { return time.Now() }
