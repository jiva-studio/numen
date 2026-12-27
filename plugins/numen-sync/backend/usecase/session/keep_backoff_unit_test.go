package session

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	domain "github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/backoff"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/usecase/session/signin"
)

const earlyRetryDistance = 5 * time.Second

func startKeepWithSession(t *testing.T) *keepHarness {
	t.Helper()
	h := newKeepHarness()
	h.signIn = signin.NewSignIn(signin.Deps{Identity: h.identity, Server: h.server, Clock: clock.System{}, Chains: h.chains})
	h.keep.deps.SignIn, h.keep.deps.Clock = h.signIn, clock.System{}
	h.keep.deps.Backoff = backoff.New(clock.System{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- h.keep.Execute(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute = %v, want %v", err, context.Canceled)
		}
	})
	synctest.Wait()
	if h.signIn.GetToken() != "tok-1" {
		t.Fatalf("token = %q, want tok-1", h.signIn.GetToken())
	}
	return h
}

func (h *keepHarness) failSignIns(t *testing.T) *atomic.Int64 {
	t.Helper()
	asked := &atomic.Int64{}
	h.server.challengeFn = func(context.Context, []byte) (domain.Challenge, error) {
		asked.Add(1)
		return domain.Challenge{}, domain.ErrUnreachable
	}
	h.refuseCall(t, "tok-1")
	if !h.keep.deps.Failures.IsFailing() {
		t.Fatal("the loop does not back off after the failed sign-in")
	}
	return asked
}

func (h *keepHarness) refuseCall(t *testing.T, token string) {
	t.Helper()
	if err := h.keep.Refresh(t.Context(), token); !errors.Is(err, domain.ErrUnreachable) {
		t.Errorf("Refresh = %v, want %v", err, domain.ErrUnreachable)
	}
	synctest.Wait()
}

func TestKeepSignsInBeforeTheBackoffEndsWhenAServerThatWasAwayRefusesTheSessionOfACall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startKeepWithSession(t)
		h.failSignIns(t)
		h.server.challengeFn = nil
		h.server.signInFn = func(context.Context, domain.Proof) (domain.Session, error) {
			return domain.Session{Token: "tok-2", ExpiresAt: getFixedNow().Add(10 * time.Minute)}, nil
		}

		h.refuseCall(t, "tok-1")
		time.Sleep(earlyRetryDistance)
		synctest.Wait()

		if token := h.signIn.GetToken(); token != "tok-2" {
			t.Errorf("token %v after the failed sign-in = %q, want tok-2", earlyRetryDistance, token)
		}
		if h.keep.deps.Failures.IsFailing() {
			t.Error("the sign-ins still count as failing after one that succeeded")
		}
	})
}

func TestKeepSignsInOnceForEachDistanceWhileCallsAreRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startKeepWithSession(t)
		asked := h.failSignIns(t)
		before := asked.Load()

		for range 20 {
			h.refuseCall(t, "tok-1")
			time.Sleep(500 * time.Millisecond)
			synctest.Wait()
		}

		if count := asked.Load() - before; count != 2 {
			t.Errorf("sign-ins during 10s of refused calls = %d, want one for each %v", count, earlyRetryDistance)
		}
	})
}

func TestKeepEarlySignInsThatFailDoNotLengthenTheBackoff(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startKeepWithSession(t)
		asked := h.failSignIns(t)
		for range 3 {
			h.refuseCall(t, "tok-1")
			time.Sleep(earlyRetryDistance)
			synctest.Wait()
		}
		before := asked.Load()

		for _, step := range []struct {
			passed time.Duration
			want   int64
		}{
			{retryAfterFailure - 3*earlyRetryDistance, 1},
			{2*retryAfterFailure - time.Second, 1},
			{time.Second, 2},
		} {
			time.Sleep(step.passed)
			synctest.Wait()
			if count := asked.Load() - before; count != step.want {
				t.Errorf("sign-ins after %v more = %d, want %d", step.passed, count, step.want)
			}
		}
	})
}

func TestKeepWaitsOutItsBackoffAfterACallWithoutASession(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := startKeepWithSession(t)
		asked := h.failSignIns(t)
		h.signIn.DropAccount()
		before := asked.Load()

		h.refuseCall(t, "")
		time.Sleep(retryAfterFailure - time.Second)
		synctest.Wait()

		if count := asked.Load() - before; count != 0 {
			t.Errorf("sign-ins during the backoff = %d, want none", count)
		}
	})
}
