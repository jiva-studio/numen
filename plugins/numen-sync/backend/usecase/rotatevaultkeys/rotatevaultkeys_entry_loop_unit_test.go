package rotatevaultkeys

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
)

type stubJitter struct {
	pick func(limit time.Duration) time.Duration
}

func (j stubJitter) Pick(limit time.Duration) time.Duration {
	if j.pick == nil {
		return limit
	}
	return j.pick(limit)
}

type stubSignIns struct{}

func (stubSignIns) CountSignIns() uint64 { return 0 }

func (stubSignIns) WatchSignIn(uint64) <-chan struct{} { return make(chan struct{}) }

type countedSignIns struct {
	mu    sync.Mutex
	next  chan struct{}
	count uint64
}

func newCountedSignIns() *countedSignIns {
	return &countedSignIns{mu: sync.Mutex{}, next: make(chan struct{}), count: 0}
}

func (s *countedSignIns) CountSignIns() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func (s *countedSignIns) WatchSignIn(count uint64) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.count > count {
		passed := make(chan struct{})
		close(passed)
		return passed
	}
	return s.next
}

func (s *countedSignIns) signIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count++
	close(s.next)
	s.next = make(chan struct{})
}

type stubRotation struct {
	calls  int
	failOn func(call int) error
}

func (r *stubRotation) Execute(context.Context) (int, error) {
	r.calls++
	if r.failOn != nil {
		return 0, r.failOn(r.calls)
	}
	return 0, nil
}

func TestNewEntry_HandlesEmptyCatalogHistory(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	u := NewRotateVaultKeys(f.deps())

	entry, err := u.deps.newCatalog().newEntry(t.Context(), nil, f.remoteID, vaultlink.CatalogBody{LocalID: "v1", Name: "Notes", Key: f.key0}, f.identity.identity)

	if err != nil {
		t.Fatal(err)
	}
	if entry.Version != 1 || entry.PrevHash != nil {
		t.Errorf("entry = version %d prevHash %x, want version 1 and nil prevHash", entry.Version, entry.PrevHash)
	}
}

func TestLoop_BackoffCapsAtLongestWaitAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	failErr := errors.New("temporary failure")
	f.chain.getErr = failErr
	h := &fakeHealth{}
	stopErr := errors.New("stop loop")
	clock := &fakeClock{
		now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		onNth: func(call int, _ time.Duration) error {
			switch call {
			case 7:
				f.chain.getErr = nil
			case 9:
				return stopErr
			}
			return nil
		},
	}

	loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h, Jitter: stubJitter{}, SignIns: stubSignIns{}}, clock, nil)
	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) {
		t.Fatalf("err = %v, want %v", err, stopErr)
	}
	wantWaits := []time.Duration{
		time.Minute,
		2 * time.Minute,
		4 * time.Minute,
		5 * time.Minute,
		5 * time.Minute,
		5 * time.Minute,
		5 * time.Minute,
		time.Minute,
		time.Minute,
	}
	if len(clock.waits) != len(wantWaits) {
		t.Fatalf("waits = %v, want %v", clock.waits, wantWaits)
	}
	for i := range wantWaits {
		if clock.waits[i] != wantWaits[i] {
			t.Errorf("wait[%d] = %v, want %v", i, clock.waits[i], wantWaits[i])
		}
	}
	if len(h.reported) != 7 {
		t.Errorf("reported count = %d, want 7", len(h.reported))
	}
	if len(h.cleared) != 1 || h.cleared[0] != failedKey {
		t.Errorf("cleared = %v, want [%s] once", h.cleared, failedKey)
	}
}

func TestLoop_ReportHandlesIgnoredErrorsTruncationAndHealthFailures(t *testing.T) {
	t.Parallel()

	t.Run("ignores ErrNoIdentity ErrUnreachable and canceled context", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h}, &fakeClock{}, nil)

		loop.report(t.Context(), session.ErrNoIdentity)
		loop.report(t.Context(), session.ErrUnreachable)

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		loop.report(canceled, errors.New("after cancel"))

		if len(h.reported) != 0 {
			t.Errorf("reported = %+v, want none", h.reported)
		}
	})

	t.Run("truncates detail longer than maxDetail runes", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{}
		loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h}, &fakeClock{}, nil)
		longText := strings.Repeat("ж", maxDetail+15)

		loop.report(t.Context(), errors.New(longText))

		if len(h.reported) != 1 {
			t.Fatalf("reported = %d, want 1", len(h.reported))
		}
		item := h.reported[0]
		if item.Key != failedKey || item.Severity != health.Warning || item.Text != failedText {
			t.Errorf("item = %+v, want key=%s severity=Warning text=%s", item, failedKey, failedText)
		}
		if got := len([]rune(item.Detail)); got != maxDetail {
			t.Errorf("detail rune count = %d, want %d", got, maxDetail)
		}
	})

	t.Run("retries clear until health accepts it", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{clearErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h}, &fakeClock{}, nil)

		loop.report(t.Context(), nil)
		if loop.isClean {
			t.Fatal("isClean = true after failed clear, want false")
		}
		h.clearErr = nil
		loop.report(t.Context(), nil)
		loop.report(t.Context(), nil)

		if len(h.cleared) != 1 {
			t.Errorf("cleared = %d, want 1 after initial clear succeeds", len(h.cleared))
		}
	})

	t.Run("keeps isFailed false when report fails", func(t *testing.T) {
		t.Parallel()
		f := newRotateFixture(t, 1)
		h := &fakeHealth{reportErr: errors.New("host busy")}
		loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h}, &fakeClock{}, nil)

		loop.report(t.Context(), errors.New("rotation error"))

		if loop.isFailed {
			t.Error("isFailed = true after failed report, want false")
		}
	})
}

func TestExecute_SkipsAReceivedShareWithoutServerCalls(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 2)
	f.host.vaults = []domain.Vault{{ID: "received", Name: "Food"}}
	f.links.links["received"] = vaultlink.Link{
		RemoteVaultID: hex.EncodeToString(bytes.Repeat([]byte{0x55}, 16)),
		Kind:          vaultlink.KindReceived,
		Received:      &vaultlink.ShareRecord{ShareRootID: hex.EncodeToString(bytes.Repeat([]byte{0x66}, 16)), Name: "Food"},
	}

	rotated, err := NewRotateVaultKeys(f.deps()).Execute(t.Context())

	if err != nil || rotated != 0 {
		t.Fatalf("got (%d, %v), want (0, nil)", rotated, err)
	}
	if f.catalog.getCalls != 0 || f.chain.calls != 0 {
		t.Errorf("catalog reads = %d, chain reads = %d, want none for a share only its owner can rotate", f.catalog.getCalls, f.chain.calls)
	}
}

func TestPickWait_BoundsAndOddDuration(t *testing.T) {
	t.Parallel()
	uZero := &Loop{jitter: stubJitter{pick: func(time.Duration) time.Duration { return 0 }}}
	if got := uZero.pickWait(10 * time.Second); got != 5*time.Second {
		t.Errorf("pickWait(10s, jitter=0) = %v, want 5s", got)
	}

	uFull := &Loop{jitter: stubJitter{pick: func(limit time.Duration) time.Duration { return limit }}}
	if got := uFull.pickWait(5); got != 5 {
		t.Errorf("pickWait(5ns, jitter=limit) = %v, want 5ns", got)
	}

	var receivedLimit time.Duration
	uMid := &Loop{jitter: stubJitter{pick: func(limit time.Duration) time.Duration {
		receivedLimit = limit
		return limit / 2
	}}}
	if got := uMid.pickWait(10 * time.Second); got != 7500*time.Millisecond || receivedLimit != 5*time.Second {
		t.Errorf("pickWait(10s, half) = %v (limit=%v), want 7.5s (limit=5s)", got, receivedLimit)
	}
}

func TestLoop_PicksFailedWaitFromUpperHalfWithJitter(t *testing.T) {
	t.Parallel()
	stopErr := errors.New("stop loop")
	clock := &fakeClock{
		onNth: func(call int, _ time.Duration) error {
			if call == 4 {
				return stopErr
			}
			return nil
		},
	}
	rot := &stubRotation{failOn: func(call int) error {
		if call <= 3 {
			return errors.New("temporary failure")
		}
		return nil
	}}
	loop := &Loop{
		rotate:  rot,
		clock:   clock,
		jitter:  stubJitter{pick: func(limit time.Duration) time.Duration { return limit / 2 }},
		signIns: stubSignIns{},
		health:  &fakeHealth{},
	}

	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) {
		t.Fatalf("err = %v, want %v", err, stopErr)
	}
	want := []time.Duration{45 * time.Second, 90 * time.Second, 3 * time.Minute, roundInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestLoop_WaitsAtLeastRetryAfterOnRateLimitedFailure(t *testing.T) {
	t.Parallel()
	stopErr := errors.New("stop loop")
	clock := &fakeClock{
		onNth: func(call int, _ time.Duration) error {
			if call == 2 {
				return stopErr
			}
			return nil
		},
	}
	rot := &stubRotation{failOn: func(call int) error {
		if call == 1 {
			return session.RateLimitedError{RetryAfter: 7 * time.Minute, Cause: errors.New("too many requests")}
		}
		return session.RateLimitedError{RetryAfter: 10 * time.Second, Cause: errors.New("too many requests")}
	}}
	loop := &Loop{
		rotate:  rot,
		clock:   clock,
		jitter:  stubJitter{},
		signIns: stubSignIns{},
		health:  &fakeHealth{},
	}

	err := loop.Execute(t.Context())

	if !errors.Is(err, stopErr) {
		t.Fatalf("err = %v, want %v", err, stopErr)
	}
	want := []time.Duration{7 * time.Minute, 2 * time.Minute}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestIsTerminal_CoversEveryTerminalError(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"device revoked", session.DeviceRevokedError{}, true},
		{"update required", session.ErrUpdateRequired, true},
		{"no identity", session.ErrNoIdentity, true},
		{"sync not chosen", session.ErrSyncNotChosen, true},
		{"unauthenticated", session.ErrUnauthenticated, true},
		{"transient", errors.New("temporary"), false},
		{"nil", nil, false},
	} {
		if got := isTerminal(tc.err); got != tc.want {
			t.Errorf("isTerminal(%s) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestLoop_StopsOnTerminalErrorUntilSignInAndResetsBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopErr := errors.New("stop loop")
	signIns := newCountedSignIns()
	rounds := make(chan int, 8)
	rot := &stubRotation{failOn: func(call int) error {
		rounds <- call
		switch call {
		case 1:
			return errors.New("temporary failure")
		case 2:
			return session.DeviceRevokedError{Chain: []byte("chain")}
		case 3:
			return errors.New("temporary failure")
		default:
			return nil
		}
	}}
	clock := &fakeClock{
		onNth: func(call int, _ time.Duration) error {
			if call == 2 {
				return stopErr
			}
			return nil
		},
	}
	loop := &Loop{
		rotate:  rot,
		clock:   clock,
		jitter:  stubJitter{},
		signIns: signIns,
		health:  &fakeHealth{},
	}
	done := make(chan error, 1)
	go func() { done <- loop.Execute(ctx) }()

	if got := <-rounds; got != 1 {
		t.Fatalf("first round = %d, want 1", got)
	}
	if got := <-rounds; got != 2 {
		t.Fatalf("second round = %d, want 2", got)
	}
	select {
	case got := <-rounds:
		t.Fatalf("round %d ran while waiting for sign-in after terminal error", got)
	case <-time.After(100 * time.Millisecond):
	}

	signIns.signIn()
	if err := <-done; !errors.Is(err, stopErr) {
		t.Fatalf("Execute() = %v, want %v", err, stopErr)
	}
	want := []time.Duration{roundInterval, roundInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestLoop_UnauthenticatedAfterOwnSignInWaitsForNextSignIn(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	signIns := newCountedSignIns()
	rounds := make(chan int, 8)
	rot := &stubRotation{failOn: func(call int) error {
		signIns.signIn()
		rounds <- call
		return session.ErrUnauthenticated
	}}
	loop := &Loop{
		rotate:  rot,
		clock:   &fakeClock{},
		jitter:  stubJitter{},
		signIns: signIns,
		health:  &fakeHealth{},
	}
	done := make(chan error, 1)
	go func() { done <- loop.Execute(ctx) }()

	<-rounds
	select {
	case got := <-rounds:
		t.Fatalf("round %d ran before a later sign-in", got)
	case <-time.After(100 * time.Millisecond):
	}

	signIns.signIn()
	select {
	case <-rounds:
	case <-time.After(5 * time.Second):
		t.Fatal("did not resume after the next sign-in")
	}

	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) || !errors.Is(err, session.ErrUnauthenticated) {
		t.Fatalf("Execute() = %v, want joined context.Canceled and ErrUnauthenticated", err)
	}
}

// watchedSignIns counts the sign-ins the rounds make and names each count the loop waits past; no later sign-in comes.
type watchedSignIns struct {
	mu      sync.Mutex
	count   uint64
	watched chan uint64
}

func newWatchedSignIns(count uint64) *watchedSignIns {
	return &watchedSignIns{mu: sync.Mutex{}, count: count, watched: make(chan uint64, 4)}
}

func (s *watchedSignIns) CountSignIns() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.count
}

func (s *watchedSignIns) WatchSignIn(count uint64) <-chan struct{} {
	s.watched <- count
	return make(chan struct{})
}

func (s *watchedSignIns) signIn() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.count++
}

func TestLoop_RunsNoOtherRoundWhenItsContextEndsDuringARound(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	stopErr := errors.New("stop loop")
	rot := &stubRotation{failOn: func(int) error {
		cancel()
		return nil
	}}
	clock := &fakeClock{onNth: func(call int, _ time.Duration) error {
		if call == 2 {
			return stopErr
		}
		return nil
	}}
	loop := &Loop{rotate: rot, clock: clock, jitter: stubJitter{}, signIns: stubSignIns{}, health: &fakeHealth{}}

	err := loop.Execute(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want the error of its context", err)
	}
	if rot.calls != 1 || len(clock.waits) != 0 {
		t.Errorf("the rotation ran %d times and the loop waited %v, want one round and no wait", rot.calls, clock.waits)
	}
}

func TestLoop_EndsWhileWaitingForASignInWhenItsContextEnds(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rot := &stubRotation{failOn: func(int) error { return session.DeviceRevokedError{Chain: []byte("chain")} }}
	signIns := newWatchedSignIns(0)
	loop := &Loop{rotate: rot, clock: &fakeClock{}, jitter: stubJitter{}, signIns: signIns, health: &fakeHealth{}}
	ended := make(chan error, 1)
	go func() { ended <- loop.Execute(ctx) }()

	select {
	case <-signIns.watched:
	case err := <-ended:
		t.Fatalf("Execute() = %v before waiting for a sign-in", err)
	}
	cancel()
	err := <-ended

	if !errors.Is(err, context.Canceled) || !errors.As(err, new(session.DeviceRevokedError)) {
		t.Errorf("Execute() = %v, want the error of its context joined with the error of the round", err)
	}
	if rot.calls != 1 {
		t.Errorf("the rotation ran %d times, want 1: no round runs after the context ended", rot.calls)
	}
}

func TestLoop_WaitsPastTheSignInsOnlyTheFailedRoundMade(t *testing.T) {
	t.Parallel()
	revoked := session.DeviceRevokedError{Chain: []byte("chain")}
	for _, tc := range []struct {
		name     string
		before   uint64
		isSignIn bool
		failure  error
		want     uint64
	}{
		{"a revoked device that signed in during the round", 0, true, revoked, 0},
		{"a revoked device signed in before the round", 1, false, revoked, 1},
		{"an unauthenticated round without a sign-in of its own", 0, false, session.ErrUnauthenticated, 0},
		{"an unauthenticated round after a sign-in of its own", 0, true, session.ErrUnauthenticated, 1},
		{"an unauthenticated round after sign-ins before it and of its own", 2, true, session.ErrUnauthenticated, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			signIns := newWatchedSignIns(tc.before)
			rot := &stubRotation{failOn: func(int) error {
				if tc.isSignIn {
					signIns.signIn()
				}
				return tc.failure
			}}
			loop := &Loop{rotate: rot, clock: &fakeClock{}, jitter: stubJitter{}, signIns: signIns, health: &fakeHealth{}}
			ended := make(chan error, 1)
			go func() { ended <- loop.Execute(ctx) }()

			select {
			case count := <-signIns.watched:
				if count != tc.want {
					t.Errorf("the loop waits past sign-in %d, want %d", count, tc.want)
				}
			case err := <-ended:
				t.Fatalf("Execute() = %v before waiting for a sign-in", err)
			}
			cancel()
			if err := <-ended; !errors.Is(err, context.Canceled) {
				t.Errorf("Execute() = %v, want the error of its context", err)
			}
		})
	}
}

func TestLoop_BacksOffFromTheFirstIntervalWhenAFailureFollowsAGoodRound(t *testing.T) {
	t.Parallel()
	stopErr := errors.New("stop loop")
	rot := &stubRotation{failOn: func(call int) error {
		if call == 2 {
			return nil
		}
		return errors.New("temporary failure")
	}}
	clock := &fakeClock{onNth: func(call int, _ time.Duration) error {
		if call == 3 {
			return stopErr
		}
		return nil
	}}
	loop := &Loop{rotate: rot, clock: clock, jitter: stubJitter{}, signIns: stubSignIns{}, health: &fakeHealth{}}

	if err := loop.Execute(t.Context()); !errors.Is(err, stopErr) {
		t.Fatalf("Execute() = %v, want %v", err, stopErr)
	}

	want := []time.Duration{roundInterval, roundInterval, roundInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v: the good round resets the backoff", clock.waits, want)
	}
}

func TestLoop_ReportKeepsTheBytesOfAnInvalidDetailOfTheLimit(t *testing.T) {
	t.Parallel()
	f := newRotateFixture(t, 1)
	h := &fakeHealth{}
	loop := NewLoop(LoopDeps{Rotate: NewRotateVaultKeys(f.deps()), Health: h}, &fakeClock{}, nil)
	detail := strings.Repeat("\xff", maxDetail)

	loop.report(t.Context(), errors.New(detail))

	if len(h.reported) != 1 || h.reported[0].Detail != detail {
		t.Errorf("reported = %+v, want one item with the detail unchanged", h.reported)
	}
}
