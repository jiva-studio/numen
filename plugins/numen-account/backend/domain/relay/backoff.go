package relay

import (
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
