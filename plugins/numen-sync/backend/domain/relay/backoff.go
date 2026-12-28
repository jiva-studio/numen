package relay

import (
	"io"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/retry"
)

const (
	firstRetry   = time.Second
	longestRetry = 10 * time.Second
)

// NewBackoff returns the pauses between the calls to the relay that failed in a row. They grow to ten seconds at most,
// since a person waits on the other device.
func NewBackoff() retry.Backoff {
	return retry.Backoff{First: firstRetry, Longest: longestRetry}
}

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
