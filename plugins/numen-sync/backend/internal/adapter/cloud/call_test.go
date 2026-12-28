package cloud

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
)

// countedCalls is a call to the server that counts its sends and answers each with the error of its turn, the last
// error again after the list ends.
type countedCalls struct {
	sends  int
	errors []error
}

func (c *countedCalls) send() (string, error) {
	c.sends++
	err := c.errors[min(c.sends, len(c.errors))-1]
	if err != nil {
		return "", err
	}
	return "answer", nil
}

func newCallCredentials(clock *unitClock, refresh func(ctx context.Context, failed string) error) credentials {
	if refresh == nil {
		refresh = func(context.Context, string) error { return nil }
	}
	cfg := Config{Token: func() string { return "session-token" }, Refresh: refresh, Clock: nil}
	if clock != nil {
		cfg.Clock = clock
	}
	return newCredentials(cfg)
}

func newBusyError(wait time.Duration) error {
	return session.RateLimitedError{RetryAfter: wait, Cause: errors.New("the sync server limits the calls")}
}

func TestCall_WaitsForABusyServerThreeTimesAndReturnsTheFourthError(t *testing.T) {
	t.Parallel()
	clock := &unitClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	server := &countedCalls{errors: []error{newBusyError(2 * time.Second)}}

	_, err := call(t.Context(), newCallCredentials(clock, nil), server.send)

	if !errors.Is(err, session.ErrRateLimited) {
		t.Fatalf("call = %v, want the error of the busy server", err)
	}
	if server.sends != 4 {
		t.Errorf("sends = %d, want 4: the first and one after each of 3 waits", server.sends)
	}
	if want := []time.Duration{2 * time.Second, 2 * time.Second, 2 * time.Second}; !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestCall_ReturnsTheAnswerAfterABusyServerAccepts(t *testing.T) {
	t.Parallel()
	clock := &unitClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	server := &countedCalls{errors: []error{newBusyError(time.Second), newBusyError(time.Second), nil}}

	answer, err := call(t.Context(), newCallCredentials(clock, nil), server.send)

	if err != nil || answer != "answer" {
		t.Fatalf("call = %q, %v, want the answer of the third send", answer, err)
	}
	if server.sends != 3 || len(clock.waits) != 2 {
		t.Errorf("sends = %d and waits = %v, want 3 sends after 2 waits", server.sends, clock.waits)
	}
}

func TestCall_WaitsOutTheLongestWaitAndFailsALongerOneAtOnce(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		wait  time.Duration
		sends int
	}{
		{name: "a wait of one nanosecond", wait: time.Nanosecond, sends: 2},
		{name: "a wait of ten seconds", wait: longestBusyWait, sends: 2},
		{name: "a wait of eleven seconds", wait: longestBusyWait + time.Second, sends: 1},
		{name: "a wait of zero", wait: 0, sends: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			clock := &unitClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
			server := &countedCalls{errors: []error{newBusyError(tc.wait), nil}}

			_, err := call(t.Context(), newCallCredentials(clock, nil), server.send)

			if server.sends != tc.sends || (err == nil) != (tc.sends == 2) {
				t.Errorf("sends = %d with error %v, want %d sends and an error only after one", server.sends, err, tc.sends)
			}
		})
	}
}

func TestCall_DoesNotWaitForAFailureThatNamesNoWait(t *testing.T) {
	t.Parallel()
	clock := &unitClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	server := &countedCalls{errors: []error{accountprotocol.ErrUnreachable, nil}}

	_, err := call(t.Context(), newCallCredentials(clock, nil), server.send)

	if !errors.Is(err, session.ErrUnreachable) {
		t.Errorf("call = %v, want the failure of the first send", err)
	}
	if server.sends != 1 || len(clock.waits) != 0 {
		t.Errorf("sends = %d and waits = %v, want 1 send and no wait", server.sends, clock.waits)
	}
}

func TestCall_ReturnsTheErrorOfABusyServerWithoutAClock(t *testing.T) {
	t.Parallel()
	server := &countedCalls{errors: []error{newBusyError(time.Second), nil}}

	_, err := call(t.Context(), newCallCredentials(nil, nil), server.send)

	if !errors.Is(err, session.ErrRateLimited) || server.sends != 1 {
		t.Errorf("call = %v after %d sends, want the error after 1 send", err, server.sends)
	}
}

func TestCall_ReturnsTheErrorAndTheContextErrorWhenTheContextEnds(t *testing.T) {
	t.Parallel()
	clock := &unitClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	server := &countedCalls{errors: []error{newBusyError(time.Second), nil}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := call(ctx, newCallCredentials(clock, nil), server.send)

	if !errors.Is(err, session.ErrRateLimited) || !errors.Is(err, context.Canceled) {
		t.Errorf("call = %v, want the error joined with the end of the context", err)
	}
	if server.sends != 1 {
		t.Errorf("sends = %d, want 1: no send after a wait that ended", server.sends)
	}
}

func TestCallSigned_ReturnsTheFailedSignInWithoutSendingAgain(t *testing.T) {
	t.Parallel()
	signIn := errors.New("the device cannot sign in")
	server := &countedCalls{errors: []error{accountprotocol.ErrUnauthenticated, nil}}
	creds := newCallCredentials(nil, func(context.Context, string) error { return signIn })

	answer, err := callSigned(t.Context(), creds, server.send)

	if !errors.Is(err, signIn) || answer != "" {
		t.Errorf("callSigned = %q, %v, want no answer and the failed sign-in", answer, err)
	}
	if server.sends != 1 {
		t.Errorf("sends = %d, want 1: no send after a failed sign-in", server.sends)
	}
}

func TestCallSigned_SendsAgainOnceAfterItSignsInAgain(t *testing.T) {
	t.Parallel()
	refreshed := []string{}
	server := &countedCalls{errors: []error{accountprotocol.ErrUnauthenticated, nil}}
	creds := newCallCredentials(nil, func(_ context.Context, failed string) error {
		refreshed = append(refreshed, failed)
		return nil
	})

	answer, err := callSigned(t.Context(), creds, server.send)

	if err != nil || answer != "answer" {
		t.Fatalf("callSigned = %q, %v, want the answer of the second send", answer, err)
	}
	if server.sends != 2 || !slices.Equal(refreshed, []string{"session-token"}) {
		t.Errorf("sends = %d and sign-ins %v, want 2 sends and one sign-in for the rejected token", server.sends, refreshed)
	}
}

func TestCallSigned_ReturnsTheErrorOfTheSecondCallAfterOneSignIn(t *testing.T) {
	t.Parallel()
	signIns := 0
	server := &countedCalls{errors: []error{accountprotocol.ErrUnauthenticated}}
	creds := newCallCredentials(nil, func(context.Context, string) error {
		signIns++
		return nil
	})

	_, err := callSigned(t.Context(), creds, server.send)

	if !errors.Is(err, session.ErrUnauthenticated) {
		t.Errorf("callSigned = %v, want the error for want of a session", err)
	}
	if server.sends != 2 || signIns != 1 {
		t.Errorf("sends = %d and sign-ins = %d, want 2 sends and 1 sign-in", server.sends, signIns)
	}
}
