package session_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

func TestPickWait_PicksFromTheUpperHalfOfTheBackoffAndAtLeastTheRetryAfter(t *testing.T) {
	pickNone := func(time.Duration) time.Duration { return 0 }
	pickHalf := func(limit time.Duration) time.Duration { return limit / 2 }
	pickAll := func(limit time.Duration) time.Duration { return limit }
	createLimit := func(retryAfter time.Duration) error {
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
		{"a longer Retry-After", pickAll, 10 * time.Second, createLimit(time.Minute), 5 * time.Second, time.Minute},
		{"a shorter Retry-After", pickAll, 10 * time.Second, createLimit(time.Second), 5 * time.Second, 10 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var limits []time.Duration
			got := session.PickWait(tc.backoff, tc.failure, func(limit time.Duration) time.Duration {
				limits = append(limits, limit)
				return tc.pick(limit)
			})

			if got != tc.want {
				t.Errorf("PickWait(%v) = %v, want %v", tc.backoff, got, tc.want)
			}
			if !slices.Equal(limits, []time.Duration{tc.wantLimit}) {
				t.Errorf("the limits of the picks are %v, want one of %v", limits, tc.wantLimit)
			}
		})
	}
}

func TestCountTriedSignIns_CountsTheSignInOfARefusedCall(t *testing.T) {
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
			if got := session.CountTriedSignIns(tc.failure, 2, tc.count); got != tc.want {
				t.Errorf("CountTriedSignIns = %d, want %d", got, tc.want)
			}
		})
	}
}
