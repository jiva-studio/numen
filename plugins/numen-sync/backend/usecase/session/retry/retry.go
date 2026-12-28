// Package retry waits before a loop calls the sync server again after a call that failed.
package retry

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
)

// PickWait returns a wait from the upper half of the backoff, or the Retry-After of a rate-limited failure when it is
// longer.
func PickWait(jitter ports.Jitter, backoff time.Duration, failure error) time.Duration {
	limited, _ := errors.AsType[session.RateLimitedError](failure)
	return max(backoff/2+jitter.Pick(backoff-backoff/2), limited.RetryAfter)
}

// WaitForSignIn returns after a sign-in that the failed call did not try, or with the error of ctx when it ends first.
// seen is the count of the sign-ins before the call.
func WaitForSignIn(ctx context.Context, signIns ports.SignIns, failure error, seen uint64) error {
	select {
	case <-signIns.WatchSignIn(countTriedSignIns(signIns, failure, seen)):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func countTriedSignIns(signIns ports.SignIns, failure error, seen uint64) uint64 {
	// The call made the first sign-in after seen itself before the refusal; only a later one brings a session it did not try.
	if errors.Is(failure, session.ErrUnauthenticated) && signIns.CountSignIns() > seen {
		return seen + 1
	}
	return seen
}
