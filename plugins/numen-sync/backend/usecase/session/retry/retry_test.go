package retry_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/retry"
)

type stubJitter struct {
	limits []time.Duration
	pick   func(limit time.Duration) time.Duration
}

func (j *stubJitter) Pick(limit time.Duration) time.Duration {
	j.limits = append(j.limits, limit)
	return j.pick(limit)
}

func TestPickWait_PicksFromTheUpperHalfOfTheBackoffAndAtLeastTheRetryAfter(t *testing.T) {
	t.Parallel()
	pickNone := func(time.Duration) time.Duration { return 0 }
	pickHalf := func(limit time.Duration) time.Duration { return limit / 2 }
	pickAll := func(limit time.Duration) time.Duration { return limit }
	limit := func(retryAfter time.Duration) error {
		return session.RateLimitedError{RetryAfter: retryAfter, Cause: errors.New("too many calls")}
	}
	for _, tc := range []struct {
		name      string
		pick      func(limit time.Duration) time.Duration
		backoff   time.Duration
		failure   error
		wantLimit time.Duration
		want      time.Duration
	}{
		{"the shortest wait", pickNone, 10 * time.Second, nil, 5 * time.Second, 5 * time.Second},
		{"a wait in the middle", pickHalf, 10 * time.Second, nil, 5 * time.Second, 7500 * time.Millisecond},
		{"the longest wait of an odd backoff", pickAll, 5, nil, 3, 5},
		{"a failure without a Retry-After", pickAll, 10 * time.Second, session.ErrUnreachable, 5 * time.Second, 10 * time.Second},
		{"a longer Retry-After", pickAll, 10 * time.Second, limit(time.Minute), 5 * time.Second, time.Minute},
		{"a shorter Retry-After", pickAll, 10 * time.Second, limit(time.Second), 5 * time.Second, 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			jitter := &stubJitter{limits: nil, pick: tc.pick}

			got := retry.PickWait(jitter, tc.backoff, tc.failure)

			if got != tc.want {
				t.Errorf("PickWait(%v) = %v, want %v", tc.backoff, got, tc.want)
			}
			if len(jitter.limits) != 1 || jitter.limits[0] != tc.wantLimit {
				t.Errorf("the limits of the jitter are %v, want one of %v", jitter.limits, tc.wantLimit)
			}
		})
	}
}

type stubSignIns struct {
	count   uint64
	next    chan struct{}
	watched uint64
}

func (s *stubSignIns) CountSignIns() uint64 { return s.count }

func (s *stubSignIns) WatchSignIn(count uint64) <-chan struct{} {
	s.watched = count
	return s.next
}

func TestWaitForSignIn_WaitsPastTheSignInTheRefusedCallMade(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		failure error
		count   uint64
		want    uint64
	}{
		{"an unauthenticated call without a sign-in of its own", session.ErrUnauthenticated, 2, 2},
		{"an unauthenticated call after a sign-in of its own", session.ErrUnauthenticated, 3, 3},
		{"an unauthenticated call with another sign-in after its own", session.ErrUnauthenticated, 4, 3},
		{"a revoked device that signed in during the call", session.DeviceRevokedError{Chain: nil, Cause: nil}, 3, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			next := make(chan struct{})
			close(next)
			signIns := &stubSignIns{count: tc.count, next: next, watched: 0}

			if err := retry.WaitForSignIn(t.Context(), signIns, tc.failure, 2); err != nil {
				t.Fatal(err)
			}

			if signIns.watched != tc.want {
				t.Errorf("waited past sign-in %d, want %d", signIns.watched, tc.want)
			}
		})
	}
}

func TestWaitForSignIn_EndsWithItsContext(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	signIns := &stubSignIns{count: 0, next: make(chan struct{}), watched: 0}

	if err := retry.WaitForSignIn(ctx, signIns, session.ErrNoIdentity, 0); !errors.Is(err, context.Canceled) {
		t.Errorf("WaitForSignIn = %v, want %v", err, context.Canceled)
	}
}
