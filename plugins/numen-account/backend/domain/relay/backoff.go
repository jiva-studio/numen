package relay

import "time"

const (
	firstRetry   = time.Second
	longestRetry = 10 * time.Second
)

// Backoff is the wait before the next call to the relay after calls that failed in a row. It doubles from one second
// up to ten seconds, since a person waits on the other device, is picked from its upper half so that the devices that
// failed together call again apart, and is never shorter than the wait the server named.
type Backoff struct{ limit time.Duration }

// Next returns the wait after one more failure in a row; named is the wait the server named, or zero. pick returns a
// duration from 0 to its limit.
func (b *Backoff) Next(named time.Duration, pick func(limit time.Duration) time.Duration) time.Duration {
	b.limit = min(max(2*b.limit, firstRetry), longestRetry)
	return max(b.limit/2+pick(b.limit-b.limit/2), named)
}

// Reset starts the doubling again from one second, after a call that succeeded.
// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="Next raises a limit under half a second to one second, so -1 and 1 start the doubling as 0 does"
func (b *Backoff) Reset() { b.limit = 0 }
