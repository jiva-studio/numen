package relay

import (
	"io"
	"time"
)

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
func (b *Backoff) Reset() { b.limit = 0 }

// PickFrom returns a pick for Next that reads random. A pick whose read fails returns its limit, the longest wait.
func PickFrom(random io.Reader) func(limit time.Duration) time.Duration {
	return func(limit time.Duration) time.Duration {
		var drawn [7]byte
		if limit <= 0 {
			return 0
		}
		if _, err := io.ReadFull(random, drawn[:]); err != nil {
			return limit
		}
		var n int64
		for _, b := range drawn {
			n = n<<8 | int64(b)
		}
		return time.Duration(n % (int64(limit) + 1))
	}
}
