package transfer

import "time"

const (
	firstRetry = time.Minute
	lastRetry  = 30 * time.Minute
	// lastShift is the first doubling of firstRetry that reaches lastRetry; a longer shift can overflow.
	lastShift = 5
)

// GetRetryWait returns how long a file the host refused waits before it is tried again after its failures-th
// refusal: a minute after the first, then twice as long after each, up to half an hour.
func GetRetryWait(failures int) time.Duration {
	return min(firstRetry<<min(failures-1, lastShift), lastRetry)
}
