package chainloop

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/health"
	"github.com/jiva-studio/numen/plugins/numen-account/backend/domain/session"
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

var (
	errFakePublish  = errors.New("fake publish failure")
	errFakeAdopt    = errors.New("fake adopt failure")
	errFakeHealth   = errors.New("fake health failure")
	errFakeWaitStop = errors.New("fake wait stop")
)

type fakeCourier struct {
	calls  int
	failOn func(call int) error
}

func (f *fakeCourier) Execute(context.Context) (bool, error) {
	f.calls++
	if f.failOn != nil {
		return false, f.failOn(f.calls)
	}
	return false, nil
}

type fakeHealth struct {
	reportErr error
	clearErr  error
	reported  []health.Item
	cleared   []string
}

func (f *fakeHealth) Report(_ context.Context, item health.Item) error {
	f.reported = append(f.reported, item)
	return f.reportErr
}

func (f *fakeHealth) Clear(_ context.Context, key string) error {
	f.cleared = append(f.cleared, key)
	return f.clearErr
}

// fakeClock ends the loop at the wait of round stopAt; its time moves on by each wait.
type fakeClock struct {
	waits  []time.Duration
	stopAt int
}

func (f *fakeClock) Now() time.Time {
	now := time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
	for _, d := range f.waits {
		now = now.Add(d)
	}
	return now
}

func (f *fakeClock) Wait(_ context.Context, d time.Duration) error {
	f.waits = append(f.waits, d)
	if len(f.waits) >= f.stopAt {
		return errFakeWaitStop
	}
	return nil
}

func TestLoop_RunsAdoptOnceAnHourWithoutAHint(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}
	rounds := int(adoptInterval/publishInterval) + 1
	clock := &fakeClock{stopAt: rounds}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	if publish.calls != rounds {
		t.Fatalf("publish ran %d times, want %d", publish.calls, rounds)
	}
	if adopt.calls != 2 {
		t.Fatalf("adopt ran %d times, want 2: at the first round and an hour later", adopt.calls)
	}
	for i, w := range clock.waits {
		if w != publishInterval {
			t.Fatalf("wait[%d] = %v, want %v", i, w, publishInterval)
		}
	}
}

func TestLoop_BackoffDoublesCapsAtOneMinuteAndResetsOnSuccess(t *testing.T) {
	t.Parallel()
	// Rounds 0..7 fail, round 8 publishes.
	publish := &fakeCourier{failOn: func(call int) error {
		if call <= 8 {
			return errFakePublish
		}
		return nil
	}}
	clock := &fakeClock{stopAt: 9}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	want := []time.Duration{
		time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second,
		time.Minute, time.Minute, time.Second,
	}
	if len(clock.waits) != len(want) {
		t.Fatalf("waits = %v, want %v", clock.waits, want)
	}
	for i := range want {
		if clock.waits[i] != want[i] {
			t.Fatalf("wait[%d] = %v, want %v", i, clock.waits[i], want[i])
		}
	}
}

func TestLoop_JoinsWaitPublishAndAdoptErrors(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(int) error { return errFakePublish }}
	adopt := &fakeCourier{failOn: func(int) error { return errFakeAdopt }}
	clock := &fakeClock{stopAt: 1}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) || !errors.Is(err, errFakePublish) || !errors.Is(err, errFakeAdopt) {
		t.Fatalf("err = %v, want joined wait, publish and adopt errors", err)
	}
}

func TestLoop_BacksOffOnAdoptFailureAlone(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(call int) error {
		if call == 1 {
			return nil
		}
		return errFakePublish
	}}
	adopt := &fakeCourier{failOn: func(int) error { return errFakeAdopt }}
	clock := &fakeClock{stopAt: 2}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	// Round 0 adopt failed -> wait doubles to 2s; round 1 publish failed -> wait stays 2s.
	if len(clock.waits) != 2 || clock.waits[0] != time.Second || clock.waits[1] != 2*time.Second {
		t.Fatalf("waits = %v, want [1s 2s]", clock.waits)
	}
}

func TestLoop_ReportPublishHealthStateMachineAndTruncation(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	h := &fakeHealth{clearErr: errFakeHealth}
	loop := NewLoop(Deps{Publish: &fakeCourier{}, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: &fakeClock{stopAt: 1}, Health: h})

	// First good round tries to clear; Clear fails, so the item stays unknown.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 1 || h.cleared[0] != publishFailedKey {
		t.Fatalf("cleared = %v, want [%s]", h.cleared, publishFailedKey)
	}

	// Second good round retries Clear and succeeds, so the item is clear.
	h.clearErr = nil
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2", len(h.cleared))
	}

	// Third good round skips Clear.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when already clean", len(h.cleared))
	}

	// Publish failure with long message truncates detail to maxDetail runes; Report fails, so the item stays clear.
	h.reportErr = errFakeHealth
	loop.reportPublish(ctx, errors.New(strings.Repeat("é", maxDetail+20)))
	if len(h.reported) != 1 {
		t.Fatalf("reported = %d, want 1", len(h.reported))
	}
	got := h.reported[0]
	if got.Key != publishFailedKey || got.Severity != health.Warning || got.Text != publishFailedText {
		t.Fatalf("reported item = %+v", got)
	}
	if utf8.RuneCountInString(got.Detail) != maxDetail {
		t.Fatalf("detail rune count = %d, want %d", utf8.RuneCountInString(got.Detail), maxDetail)
	}

	// Because Report failed, a subsequent good round does not call Clear while the item is clear.
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 2 {
		t.Fatalf("cleared = %d, want 2 when Report had failed", len(h.cleared))
	}

	// Now Report succeeds, so the item is raised and the next good round calls Clear.
	h.reportErr = nil
	loop.reportPublish(ctx, errFakePublish)
	loop.reportPublish(ctx, nil)
	if len(h.cleared) != 3 {
		t.Fatalf("cleared = %d, want 3 after reported failure cleared", len(h.cleared))
	}
}

type blockingClock struct{ waits chan time.Duration }

func (c *blockingClock) Now() time.Time {
	return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
}

func (c *blockingClock) Wait(ctx context.Context, d time.Duration) error {
	c.waits <- d
	<-ctx.Done()
	return ctx.Err()
}

func TestLoop_AdoptsTheChainAtOnceWhenTheServerNamesALongerOne(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}
	clock, hinted := &blockingClock{waits: make(chan time.Duration, 4)}, make(chan struct{})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() {
		done <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}).Execute(ctx)
	}()
	<-clock.waits

	hinted <- struct{}{}
	<-clock.waits
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want the error of its context", err)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times, want 2: at the first round and at the round after the hint", adopt.calls)
	}
}

func TestLoop_AdoptsAgainAtTheNextRoundAfterAFailedAdopt(t *testing.T) {
	t.Parallel()
	adopt := &fakeCourier{failOn: func(call int) error {
		if call <= 2 {
			return errFakeAdopt
		}
		return nil
	}}
	clock := &fakeClock{stopAt: 5}

	err := NewLoop(Deps{
		Publish: &fakeCourier{}, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 3 {
		t.Errorf("adopt ran %d times in 5 rounds, want 3: twice failed, once adopted, then not before an hour", adopt.calls)
	}
	want := []time.Duration{time.Second, 2 * time.Second, time.Second, time.Second, time.Second}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v: the failed adopts back off and the adopted round resets the wait", clock.waits, want)
	}
}

func TestPickWait_BoundsAndOddDuration(t *testing.T) {
	t.Parallel()
	uZero := NewLoop(Deps{Jitter: stubJitter{pick: func(time.Duration) time.Duration { return 0 }}})
	if got := uZero.pickWait(10 * time.Second); got != 5*time.Second {
		t.Errorf("pickWait(10s, jitter=0) = %v, want 5s", got)
	}

	uFull := NewLoop(Deps{Jitter: stubJitter{pick: func(limit time.Duration) time.Duration { return limit }}})
	if got := uFull.pickWait(5); got != 5 {
		t.Errorf("pickWait(5ns, jitter=limit) = %v, want 5ns", got)
	}

	var receivedLimit time.Duration
	uMid := NewLoop(Deps{Jitter: stubJitter{pick: func(limit time.Duration) time.Duration {
		receivedLimit = limit
		return limit / 2
	}}})
	if got := uMid.pickWait(10 * time.Second); got != 7500*time.Millisecond || receivedLimit != 5*time.Second {
		t.Errorf("pickWait(10s, half) = %v (limit=%v), want 7.5s (limit=5s)", got, receivedLimit)
	}
}

func TestLoop_PicksFailedWaitFromUpperHalfWithJitter(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(call int) error {
		if call <= 3 {
			return errFakePublish
		}
		return nil
	}}
	clock := &fakeClock{stopAt: 4}
	jitter := stubJitter{pick: func(limit time.Duration) time.Duration { return limit / 2 }}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: jitter, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	want := []time.Duration{750 * time.Millisecond, 1500 * time.Millisecond, 3 * time.Second, publishInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestLoop_WaitsAtLeastRetryAfterFromPublishOrAdopt(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(call int) error {
		switch call {
		case 1:
			return nil
		case 2:
			return session.RateLimitedError{RetryAfter: 45 * time.Second, Cause: errFakePublish}
		default:
			return session.RateLimitedError{RetryAfter: 100 * time.Millisecond, Cause: errFakePublish}
		}
	}}
	adopt := &fakeCourier{failOn: func(call int) error {
		if call == 1 {
			return session.RateLimitedError{RetryAfter: 2 * time.Minute, Cause: errFakeAdopt}
		}
		return nil
	}}
	clock := &fakeClock{stopAt: 3}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	want := []time.Duration{2 * time.Minute, 45 * time.Second, 4 * time.Second}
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
		{"no identity", session.ErrNoIdentity, false},
		{"unauthenticated", session.ErrUnauthenticated, true},
		{"transient", errFakePublish, false},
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
	signIns := newCountedSignIns()
	rounds := make(chan int, 8)
	publish := &fakeCourier{failOn: func(call int) error {
		rounds <- call
		switch call {
		case 1:
			return errFakePublish
		case 2:
			return session.DeviceRevokedError{Chain: []byte("chain")}
		case 3:
			return errFakePublish
		default:
			return nil
		}
	}}
	clock := &fakeClock{stopAt: 2}
	done := make(chan error, 1)
	go func() {
		done <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{}}).Execute(ctx)
	}()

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
	if err := <-done; !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("Execute() = %v, want %v", err, errFakeWaitStop)
	}
	// Round 1 fails with 1s backoff, round 2 is terminal and resets backoff on sign-in, round 3 fails at 1s again.
	want := []time.Duration{publishInterval, publishInterval}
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
	publish := &fakeCourier{failOn: func(call int) error {
		signIns.signIn()
		rounds <- call
		return session.ErrUnauthenticated
	}}
	done := make(chan error, 1)
	go func() {
		done <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: &fakeClock{stopAt: 1}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{}}).Execute(ctx)
	}()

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

type releasableClock struct {
	waits   chan time.Duration
	release chan error
}

func (c *releasableClock) Now() time.Time {
	return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
}

func (c *releasableClock) Wait(ctx context.Context, d time.Duration) error {
	c.waits <- d
	select {
	case err := <-c.release:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestLoop_HintDoesNotBypassRetryAfterAndStillTriggersAdoptAfterDeadline(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rounds := make(chan int, 8)
	publish := &fakeCourier{failOn: func(call int) error {
		rounds <- call
		if call == 1 {
			return session.RateLimitedError{RetryAfter: 30 * time.Second, Cause: errFakePublish}
		}
		return nil
	}}
	adopt := &fakeCourier{}
	clock := &releasableClock{waits: make(chan time.Duration, 4), release: make(chan error, 4)}
	hinted := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- NewLoop(Deps{
			Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted,
		}).Execute(ctx)
	}()

	if got := <-rounds; got != 1 {
		t.Fatalf("first round = %d, want 1", got)
	}
	if got := <-clock.waits; got != 30*time.Second {
		t.Fatalf("first wait = %v, want 30s", got)
	}

	hinted <- struct{}{}
	select {
	case got := <-rounds:
		t.Fatalf("round %d ran before Retry-After expired", got)
	case <-time.After(100 * time.Millisecond):
	}

	clock.release <- nil
	if got := <-rounds; got != 2 {
		t.Fatalf("second round = %d, want 2", got)
	}
	<-clock.waits
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times, want 2: initial round and after retained hint", adopt.calls)
	}
}

// watchedSignIns counts the sign-ins the couriers make and names each count the loop waits past; no later sign-in comes.
type watchedSignIns struct {
	mu      sync.Mutex
	count   uint64
	watched chan uint64
}

func newWatchedSignIns() *watchedSignIns {
	return &watchedSignIns{mu: sync.Mutex{}, count: 0, watched: make(chan uint64, 4)}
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
	publish := &fakeCourier{failOn: func(int) error {
		cancel()
		return nil
	}}
	clock := &fakeClock{stopAt: 3}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(ctx)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want the error of its context", err)
	}
	if publish.calls != 1 || len(clock.waits) != 0 {
		t.Errorf("publish ran %d times and the loop waited %v, want one round and no wait", publish.calls, clock.waits)
	}
}

func TestLoop_WaitsForASignInWhenTheAdoptOfARevokedDeviceFails(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	revoked := session.DeviceRevokedError{Chain: []byte("chain")}
	publish, adopt := &fakeCourier{}, &fakeCourier{failOn: func(int) error { return revoked }}
	signIns := newWatchedSignIns()
	ended := make(chan error, 1)
	go func() {
		ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 1}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{}}).Execute(ctx)
	}()

	select {
	case count := <-signIns.watched:
		if count != 0 {
			t.Errorf("the loop waits past sign-in %d, want 0", count)
		}
	case err := <-ended:
		t.Fatalf("Execute() = %v before waiting for a sign-in", err)
	}
	cancel()
	err := <-ended

	if !errors.Is(err, context.Canceled) || !errors.As(err, new(session.DeviceRevokedError)) {
		t.Errorf("Execute() = %v, want the error of its context joined with the error of the adopt", err)
	}
	if publish.calls != 1 || adopt.calls != 1 {
		t.Errorf("publish ran %d times and adopt %d, want one round before the end of the context", publish.calls, adopt.calls)
	}
}

func TestLoop_WaitsPastTheSignInTheAdoptMadeBeforeItFailedUnauthenticated(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	signIns := newWatchedSignIns()
	adopt := &fakeCourier{failOn: func(int) error {
		signIns.signIn()
		return session.ErrUnauthenticated
	}}
	ended := make(chan error, 1)
	go func() {
		ended <- NewLoop(Deps{Publish: &fakeCourier{}, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 1}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{}}).Execute(ctx)
	}()

	select {
	case count := <-signIns.watched:
		if count != 1 {
			t.Errorf("the loop waits past sign-in %d, want 1: the sign-in of the failed adopt brings no new session", count)
		}
	case err := <-ended:
		t.Fatalf("Execute() = %v before waiting for a sign-in", err)
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() = %v, want the error of its context", err)
	}
}

func TestLoop_BacksOffFromTheFirstIntervalWhenAFailureFollowsAGoodRound(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{failOn: func(call int) error {
		if call == 1 {
			return nil
		}
		return errFakePublish
	}}
	clock := &fakeClock{stopAt: 3}

	err := NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}}).Execute(t.Context())

	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}
	want := []time.Duration{publishInterval, publishInterval, 2 * publishInterval}
	if !slices.Equal(clock.waits, want) {
		t.Errorf("waits = %v, want %v", clock.waits, want)
	}
}

func TestLoop_EndsTheWaitOfAFailedRoundAtAHint(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		publish, adopt := &fakeCourier{failOn: func(int) error { return errFakePublish }}, &fakeCourier{}
		clock, hinted := &blockingClock{waits: make(chan time.Duration, 4)}, make(chan struct{})
		ended := make(chan error, 1)
		go func() {
			ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}).Execute(ctx)
		}()
		<-clock.waits

		hinted <- struct{}{}
		synctest.Wait()

		if publish.calls != 2 || adopt.calls != 2 {
			t.Errorf("publish ran %d times and adopt %d, want a second round of both at the hint", publish.calls, adopt.calls)
		}
		cancel()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() = %v, want the error of its context", err)
		}
	})
}

func TestLoop_KeepsTheWaitOfTheShortestRetryAfterAtAHint(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		limited := session.RateLimitedError{RetryAfter: time.Nanosecond, Cause: errFakePublish}
		publish := &fakeCourier{failOn: func(int) error { return limited }}
		clock, hinted := &blockingClock{waits: make(chan time.Duration, 4)}, make(chan struct{})
		ended := make(chan error, 1)
		go func() {
			ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}).Execute(ctx)
		}()
		<-clock.waits

		hinted <- struct{}{}
		synctest.Wait()

		if publish.calls != 1 {
			t.Errorf("publish ran %d times, want 1: a hint does not end the wait a rate-limited answer asked for", publish.calls)
		}
		cancel()
		if err := <-ended; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() = %v, want the error of its context", err)
		}
	})
}

// cancelingClock waits until its context ends, then ends the context of the loop before it returns.
type cancelingClock struct {
	waits  chan time.Duration
	cancel context.CancelFunc
}

func (c *cancelingClock) Now() time.Time {
	return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
}

func (c *cancelingClock) Wait(ctx context.Context, d time.Duration) error {
	c.waits <- d
	<-ctx.Done()
	c.cancel()
	return ctx.Err()
}

func TestLoop_EndsWhenItsContextEndsWhileAHintEndsTheWait(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	publish := &fakeCourier{}
	clock, hinted := &cancelingClock{waits: make(chan time.Duration, 4), cancel: cancel}, make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}).Execute(ctx)
	}()
	<-clock.waits

	hinted <- struct{}{}
	err := <-ended

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want the error of its context", err)
	}
	if publish.calls != 1 {
		t.Errorf("publish ran %d times, want 1: no round runs after the context ended", publish.calls)
	}
}

func TestLoop_WaitsPastTheSignInsOfBothCouriersWhenBothFailedUnauthenticated(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	signIns := newWatchedSignIns()
	unauthenticated := func(int) error {
		signIns.signIn()
		return session.ErrUnauthenticated
	}
	publish, adopt := &fakeCourier{failOn: unauthenticated}, &fakeCourier{failOn: unauthenticated}
	ended := make(chan error, 1)
	go func() {
		ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 1}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{}}).Execute(ctx)
	}()

	select {
	case count := <-signIns.watched:
		if count != 2 {
			t.Errorf("the loop waits past sign-in %d, want 2: each courier signed in once before it failed", count)
		}
	case err := <-ended:
		t.Fatalf("Execute() = %v before waiting for a sign-in", err)
	}
	cancel()
	if err := <-ended; !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() = %v, want the error of its context", err)
	}
}

type noStale struct{}

func (noStale) GetStaleChainLength() uint32 { return 0 }

func TestLoop_ShowsAFailedPublishWithItsReasonTruncatedTo500Characters(t *testing.T) {
	t.Parallel()
	for length, want := range map[int]int{499: 499, 500: 500, 501: 500} {
		reason := errors.New(strings.Repeat("é", length))
		h := &fakeHealth{}

		err := NewLoop(Deps{
			Publish: &fakeCourier{failOn: func(int) error { return reason }}, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: &fakeClock{stopAt: 1},
			Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: h,
		}).Execute(t.Context())
		if !errors.Is(err, reason) {
			t.Fatalf("Execute = %v, want the failure of the publish", err)
		}

		if len(h.reported) != 1 || h.reported[0].Key != publishFailedKey || utf8.RuneCountInString(h.reported[0].Detail) != want {
			t.Errorf("a reason of %d characters: reported %+v, want one item with %d characters of the reason", length, h.reported, want)
		}
	}
}

// failingHintedClock waits until its context ends at the first wait, then fails with its own error; a later wait fails at once.
type failingHintedClock struct {
	waits chan time.Duration
	err   error
	calls int
}

func (c *failingHintedClock) Now() time.Time {
	return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
}

func (c *failingHintedClock) Wait(ctx context.Context, d time.Duration) error {
	c.waits <- d
	if c.calls++; c.calls == 1 {
		<-ctx.Done()
	}
	return c.err
}

func TestLoop_EndsWithTheFailureOfAWaitAHintEnded(t *testing.T) {
	t.Parallel()
	publish := &fakeCourier{}
	clock, hinted := &failingHintedClock{waits: make(chan time.Duration, 4), err: errFakeWaitStop}, make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		deps := Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}
		ended <- NewLoop(deps).Execute(t.Context())
	}()
	<-clock.waits

	hinted <- struct{}{}

	if err := <-ended; !errors.Is(err, errFakeWaitStop) || publish.calls != 1 {
		t.Errorf("Execute() = %v after %d rounds, want the failure of the wait after one round", err, publish.calls)
	}
}

// quietCancelingClock waits until its context ends, then ends the context of the loop and returns no error.
type quietCancelingClock struct {
	waits  chan time.Duration
	cancel context.CancelFunc
}

func (c *quietCancelingClock) Now() time.Time {
	return time.Date(2026, time.November, 24, 12, 0, 0, 0, time.UTC)
}

func (c *quietCancelingClock) Wait(ctx context.Context, d time.Duration) error {
	c.waits <- d
	<-ctx.Done()
	c.cancel()
	return nil
}

func TestLoop_EndsWhenItsContextEndsWhileAHintEndsAWaitThatReturnsNoError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	publish := &fakeCourier{}
	clock, hinted := &quietCancelingClock{waits: make(chan time.Duration, 4), cancel: cancel}, make(chan struct{})
	ended := make(chan error, 1)
	go func() {
		ended <- NewLoop(Deps{Publish: publish, Stale: noStale{}, Adopt: &fakeCourier{}, Clock: clock, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{}, Hinted: hinted}).Execute(ctx)
	}()
	<-clock.waits

	hinted <- struct{}{}
	err := <-ended

	if !errors.Is(err, context.Canceled) || publish.calls != 1 {
		t.Errorf("Execute() = %v after %d rounds, want the error of its context after one round", err, publish.calls)
	}
}

// staleAfter names a longer chain of the server from the round after the one given.
type staleAfter struct {
	publish *fakeCourier
	round   int
	length  uint32
}

func (s staleAfter) GetStaleChainLength() uint32 {
	if s.publish.calls > s.round {
		return s.length
	}
	return 0
}

func TestLoop_AdoptsAtOnceWhenTheCoreNamesALongerChainOfTheServer(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleAfter{publish: publish, round: 2, length: 9}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 5 rounds, want 2: at the start and once for the longer chain", adopt.calls)
	}
}

func TestLoop_AdoptsAgainAfterEachSignIn(t *testing.T) {
	t.Parallel()
	publish, adopt, signIns := &fakeCourier{}, &fakeCourier{}, newCountedSignIns()
	publish.failOn = func(call int) error {
		if call == 2 {
			signIns.signIn()
		}
		return nil
	}

	err := NewLoop(Deps{
		Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 4}, Jitter: stubJitter{}, SignIns: signIns, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 4 rounds, want 2: at the start and after the sign-in", adopt.calls)
	}
}

func TestLoop_WaitsForAnIdentityOrTheChoiceWithoutAFailure(t *testing.T) {
	t.Parallel()
	for _, missing := range []error{session.ErrNoIdentity, session.ErrNotChosen} {
		health := &fakeHealth{}
		publish := &fakeCourier{failOn: func(int) error { return missing }}
		adopt := &fakeCourier{failOn: func(int) error { return missing }}

		err := NewLoop(Deps{
			Publish: publish, Stale: noStale{}, Adopt: adopt, Clock: &fakeClock{stopAt: 3}, Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: health,
		}).Execute(t.Context())

		if !errors.Is(err, errFakeWaitStop) || errors.Is(err, missing) {
			t.Fatalf("%v: err = %v, want only the end of the wait", missing, err)
		}
		if len(health.reported) != 0 || adopt.calls != 3 {
			t.Errorf("%v: reported %v and adopted %d times, want no failure and an adopt each round", missing, health.reported, adopt.calls)
		}
	}
}

func TestLoop_AdoptsAtOnceWhenTheCoreNamesALongerChainOfOneDevice(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleAfter{publish: publish, round: 2, length: 1}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 2 {
		t.Errorf("adopt ran %d times in 5 rounds, want 2: at the start and once for the longer chain", adopt.calls)
	}
}

// staleUntil names a longer chain of the server in the rounds before the one given, and none after.
type staleUntil struct {
	publish *fakeCourier
	round   int
	length  uint32
}

func (s staleUntil) GetStaleChainLength() uint32 {
	if s.publish.calls < s.round {
		return s.length
	}
	return 0
}

func TestLoop_AdoptsNoMoreOnceTheCoreNamesNoLongerChain(t *testing.T) {
	t.Parallel()
	publish, adopt := &fakeCourier{}, &fakeCourier{}

	err := NewLoop(Deps{
		Publish: publish, Stale: staleUntil{publish: publish, round: 3, length: 9}, Adopt: adopt, Clock: &fakeClock{stopAt: 5},
		Jitter: stubJitter{}, SignIns: stubSignIns{}, Health: &fakeHealth{},
	}).Execute(t.Context())
	if !errors.Is(err, errFakeWaitStop) {
		t.Fatalf("err = %v, want %v", err, errFakeWaitStop)
	}

	if adopt.calls != 1 {
		t.Errorf("adopt ran %d times in 5 rounds, want 1: the longer chain was named from the start", adopt.calls)
	}
}
