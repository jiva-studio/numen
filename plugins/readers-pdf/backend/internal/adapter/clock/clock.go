// Package clock provides the time source of the PDF reader plugin.
package clock

import "time"

// StartTimer waits for the duration to elapse and then calls f in its own goroutine.
func StartTimer(d time.Duration, f func()) *time.Timer {
	return time.AfterFunc(d, f)
}
