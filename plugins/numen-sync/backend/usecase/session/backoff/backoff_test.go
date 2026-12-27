package backoff_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/backoff"
)

const (
	wholeWait          = 30 * time.Second
	earlyRetryDistance = 5 * time.Second
)

func startWait(ctx context.Context, b *backoff.Backoff) <-chan error {
	ended := make(chan error, 1)
	go func() { ended <- b.Wait(ctx, wholeWait) }()
	synctest.Wait()
	return ended
}

func TestBackoff_EndsEarlyOnlyAfterAFailureToReachTheServer(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failure  error
		calledAt time.Duration
		isEarly  bool
		want     time.Duration
	}{
		{"no early end", domain.ErrUnreachable, 0, false, wholeWait},
		{"an early end before the shortest distance", domain.ErrUnreachable, time.Second, true, earlyRetryDistance},
		{"an early end after the shortest distance", domain.ErrUnreachable, 12 * time.Second, true, 12 * time.Second},
		{"a server that needs another version", domain.ErrUpdateRequired, time.Second, true, wholeWait},
		{"a server that limits the calls", domain.ErrRateLimited, time.Second, true, wholeWait},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				b := backoff.New(clock.System{})
				b.SetFailure(tc.failure)
				started := clock.System{}.Now()
				ended := startWait(t.Context(), b)

				time.Sleep(tc.calledAt)
				if tc.isEarly {
					b.EndEarly()
				}

				if err := <-ended; err != nil {
					t.Fatalf("Wait = %v, want nil", err)
				}
				waited := clock.System{}.Now().Sub(started)
				if waited != tc.want {
					t.Errorf("waited %v, want %v", waited, tc.want)
				}
			})
		})
	}
}

func TestBackoff_RestOfAShortenedWaitKeepsItsEnd(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := backoff.New(clock.System{})
		b.SetFailure(domain.ErrUnreachable)
		ended := startWait(t.Context(), b)
		b.EndEarly()
		if err := <-ended; err != nil {
			t.Fatal(err)
		}

		if rest := b.GetRest(); rest != wholeWait-earlyRetryDistance {
			t.Errorf("rest = %v, want %v", rest, wholeWait-earlyRetryDistance)
		}
		b.SetFailure(domain.ErrUpdateRequired)
		if rest := b.GetRest(); rest != 0 {
			t.Errorf("rest after another failure = %v, want 0", rest)
		}
		b.SetFailure(nil)
		b.SetFailure(domain.ErrUnreachable)
		if rest := b.GetRest(); rest != 0 {
			t.Errorf("rest of a failure after a sign-in that succeeded = %v, want 0", rest)
		}
	})
}

func TestBackoff_HasNoRestAfterAWholeWait(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		b := backoff.New(clock.System{})
		b.SetFailure(domain.ErrUnreachable)

		if err := b.Wait(t.Context(), wholeWait); err != nil {
			t.Fatal(err)
		}

		if rest := b.GetRest(); rest != 0 {
			t.Errorf("rest = %v, want 0", rest)
		}
	})
}

func TestBackoff_WaitEndsWithItsContext(t *testing.T) {
	for _, isEarly := range []bool{false, true} {
		synctest.Test(t, func(t *testing.T) {
			b := backoff.New(clock.System{})
			b.SetFailure(domain.ErrUnreachable)
			ctx, cancel := context.WithCancel(t.Context())
			ended := startWait(ctx, b)
			if isEarly {
				b.EndEarly()
				synctest.Wait()
			}

			cancel()

			if err := <-ended; !errors.Is(err, context.Canceled) {
				t.Errorf("Wait after an early end (%v) = %v, want %v", isEarly, err, context.Canceled)
			}
		})
	}
}
