package session

import (
	"errors"
	"time"
)

// PickWait returns the wait before a loop calls the server again: a pick from the upper half of the backoff, or the
// Retry-After of a rate-limited failure when it is longer. pick returns a duration from 0 to the limit, both included.
func PickWait(backoff time.Duration, failure error, pick func(limit time.Duration) time.Duration) time.Duration {
	limited, _ := errors.AsType[RateLimitedError](failure)
	return max(backoff/2+pick(backoff-backoff/2), limited.RetryAfter)
}

// CountTriedSignIns returns the count of the sign-ins a failed call tried. seen is the count before the call and count
// the one after it: a call that is unauthenticated made the first sign-in after seen itself, and only a later one brings a
// session it did not try.
func CountTriedSignIns(failure error, seen, count uint64) uint64 {
	if errors.Is(failure, ErrUnauthenticated) && count > seen {
		return seen + 1
	}
	return seen
}
