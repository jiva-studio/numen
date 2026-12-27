package watchchanges

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/vaultlink"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/ports"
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

type waitRequest struct {
	duration time.Duration
	release  chan error
}

type stubClock struct {
	mu       sync.Mutex
	requests chan waitRequest
	waits    []time.Duration
	autoErr  error
	autoPass bool
	step     time.Duration
	nows     int
}

func createBlockingClock() *stubClock {
	return &stubClock{requests: make(chan waitRequest, 32)}
}

func createAutoClock(err error) *stubClock {
	return &stubClock{autoPass: true, autoErr: err}
}

// Now moves by step at each call, so a stream lives step between its open and its end.
func (c *stubClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nows++
	return time.Unix(1_700_000_000, 0).Add(time.Duration(c.nows) * c.step)
}

func (c *stubClock) Wait(ctx context.Context, d time.Duration) error {
	c.mu.Lock()
	c.waits = append(c.waits, d)
	autoPass := c.autoPass
	autoErr := c.autoErr
	c.mu.Unlock()
	if autoPass {
		if autoErr != nil {
			return autoErr
		}
		return ctx.Err()
	}
	req := waitRequest{duration: d, release: make(chan error, 1)}
	c.requests <- req
	select {
	case err := <-req.release:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *stubClock) getWaits() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.waits)
}

// awaitWaitOf returns the next wait of the duration and leaves the waits before it, such as those for a silent stream, blocked.
func (c *stubClock) awaitWaitOf(t *testing.T, want time.Duration) waitRequest {
	t.Helper()
	limit := time.After(5 * time.Second)
	for {
		select {
		case req := <-c.requests:
			if req.duration == want {
				return req
			}
		case <-limit:
			t.Fatalf("no wait of %v", want)
		}
	}
}

type stubWatch struct {
	heartbeat time.Duration
	receive   func(ctx context.Context) (ports.HintEvent, error)
	closeErr  error
	mu        sync.Mutex
	closeCnt  int
}

func (w *stubWatch) GetHeartbeat() time.Duration { return w.heartbeat }

func (w *stubWatch) Receive(ctx context.Context) (ports.HintEvent, error) {
	return w.receive(ctx)
}

func (w *stubWatch) Close() error {
	w.mu.Lock()
	w.closeCnt++
	w.mu.Unlock()
	return w.closeErr
}

func (w *stubWatch) getCloseCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.closeCnt
}

type stubSignIns struct{}

func (stubSignIns) CountSignIns() uint64 { return 0 }

func (stubSignIns) WatchSignIn(uint64) <-chan struct{} { return make(chan struct{}) }

type stubHints struct {
	watch func(ctx context.Context) (ports.Watch, error)
}

func (h stubHints) Watch(ctx context.Context) (ports.Watch, error) {
	return h.watch(ctx)
}

type stubHost struct {
	ports.Host
	vaults []domain.Vault
	err    error
	calls  int
}

func (h *stubHost) GetVaults(context.Context) ([]domain.Vault, error) {
	h.calls++
	return h.vaults, h.err
}

type stubLinks struct {
	ports.Links
	links map[domain.VaultID]vaultlink.Link
	errs  map[domain.VaultID]error
}

func (l *stubLinks) ReadLink(_ context.Context, id domain.VaultID) (vaultlink.Link, error) {
	if err, ok := l.errs[id]; ok {
		return vaultlink.Link{}, err
	}
	return l.links[id], nil
}

type stubWaker struct {
	mu     sync.Mutex
	woken  []domain.VaultID
	all    int
	allNow int
	notify chan domain.VaultID
}

// stubSnapshot records what the stream told it.
type stubSnapshot struct {
	mu       sync.Mutex
	opens    int
	closes   int
	accounts []ports.AccountHint
	shares   []ports.ShareHint
}

func (s *stubSnapshot) OpenStream() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.opens++
}

func (s *stubSnapshot) CloseStream() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closes++
}

func (s *stubSnapshot) ApplyAccount(hint ports.AccountHint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.accounts = append(s.accounts, hint)
}

func (s *stubSnapshot) ApplyShare(hint ports.ShareHint) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shares = append(s.shares, hint)
}

type stubChain struct{ wakes int }

func (c *stubChain) PutChainStale(context.Context, uint32) error {
	c.wakes++
	return nil
}

func (w *stubWaker) WakeAll() {
	w.mu.Lock()
	w.all++
	w.mu.Unlock()
}

func (w *stubWaker) WakeAllNow() {
	w.mu.Lock()
	w.allNow++
	w.mu.Unlock()
}

func (w *stubWaker) WakeForSeq(vault domain.VaultID, _ uint64) {
	w.mu.Lock()
	w.woken = append(w.woken, vault)
	w.mu.Unlock()
	if w.notify != nil {
		w.notify <- vault
	}
}

func (w *stubWaker) getWoken() []domain.VaultID {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.woken)
}

func (w *stubWaker) countAll() (all, allNow int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.all, w.allNow
}

func TestPickWait_BoundsAndOddDuration(t *testing.T) {
	t.Parallel()
	uZero := NewWatchChanges(Deps{Jitter: stubJitter{pick: func(time.Duration) time.Duration { return 0 }}})
	if got := uZero.pickWait(10 * time.Second); got != 5*time.Second {
		t.Errorf("pickWait(10s, jitter=0) = %v, want 5s", got)
	}

	uFull := NewWatchChanges(Deps{Jitter: stubJitter{pick: func(limit time.Duration) time.Duration { return limit }}})
	if got := uFull.pickWait(5); got != 5 {
		t.Errorf("pickWait(5ns, jitter=limit) = %v, want 5ns", got)
	}

	var receivedLimit time.Duration
	uMid := NewWatchChanges(Deps{Jitter: stubJitter{pick: func(limit time.Duration) time.Duration {
		receivedLimit = limit
		return limit / 2
	}}})
	if got := uMid.pickWait(10 * time.Second); got != 7500*time.Millisecond || receivedLimit != 5*time.Second {
		t.Errorf("pickWait(10s, half) = %v (limit=%v), want 7.5s (limit=5s)", got, receivedLimit)
	}
}

func TestWakeFor_FiltersByHeartbeatHostErrorLinkErrorRemoteAndSeq(t *testing.T) {
	t.Parallel()
	host := &stubHost{
		vaults: []domain.Vault{
			{ID: "v-err"},
			{ID: "v-other"},
			{ID: "v-equal"},
			{ID: "v-ahead"},
			{ID: "v-behind-1"},
			{ID: "v-behind-2"},
		},
	}
	links := &stubLinks{
		errs: map[domain.VaultID]error{"v-err": errors.New("no link")},
		links: map[domain.VaultID]vaultlink.Link{
			"v-other":    {RemoteVaultID: "remote-other", ServerSeq: 1},
			"v-equal":    {RemoteVaultID: "remote-a", ServerSeq: 10},
			"v-ahead":    {RemoteVaultID: "remote-a", ServerSeq: 11},
			"v-behind-1": {RemoteVaultID: "remote-a", ServerSeq: 9},
			"v-behind-2": {RemoteVaultID: "remote-a", ServerSeq: 0},
		},
	}
	waker := &stubWaker{}
	u := NewWatchChanges(Deps{Host: host, Links: links, Waker: waker, Snapshot: &stubSnapshot{}, Chain: &stubChain{}})

	// Heartbeat does not query host or wake anything.
	u.wakeFor(t.Context(), ports.HintEvent{RemoteVaultID: "", Seq: 99})
	if host.calls != 0 || len(waker.getWoken()) != 0 {
		t.Fatalf("heartbeat calls=%d woken=%v, want 0, empty", host.calls, waker.getWoken())
	}

	// Host error returns early without waking.
	host.err = errors.New("host down")
	u.wakeFor(t.Context(), ports.HintEvent{RemoteVaultID: "remote-a", Seq: 10})
	if len(waker.getWoken()) != 0 {
		t.Fatalf("host error woken=%v, want empty", waker.getWoken())
	}

	// Matching remote vaults with strictly lower ServerSeq are woken.
	host.err = nil
	u.wakeFor(t.Context(), ports.HintEvent{RemoteVaultID: "remote-a", Seq: 10})
	want := []domain.VaultID{"v-behind-1", "v-behind-2"}
	if got := waker.getWoken(); !slices.Equal(got, want) {
		t.Errorf("woken = %v, want %v", got, want)
	}
}

func TestExecute_BackoffDoublesToCapAndResetsAfterAStreamThatLasted(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	clock := createBlockingClock()
	clock.step = longestRetryWait
	attempt := 0
	hints := stubHints{
		watch: func(context.Context) (ports.Watch, error) {
			attempt++
			// Fail 8 times to reach longestRetryWait (3, 6, 12, 24, 48, 96, 120, 120), then succeed once.
			if attempt <= 8 {
				return nil, errors.New("dial failed")
			}
			return &stubWatch{
				heartbeat: 5 * time.Second,
				receive: func(context.Context) (ports.HintEvent, error) {
					return ports.HintEvent{}, errors.New("stream ended")
				},
			}, nil
		},
	}

	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints:   hints,
		SignIns: stubSignIns{},
		Clock:   clock,
		Jitter:  stubJitter{},
	})

	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	wantWaits := []time.Duration{
		3 * time.Second,
		6 * time.Second,
		12 * time.Second,
		24 * time.Second,
		48 * time.Second,
		96 * time.Second,
		120 * time.Second,
		120 * time.Second,
	}
	for i, want := range wantWaits {
		req := <-clock.requests
		if req.duration != want {
			t.Fatalf("backoff[%d] = %v, want %v", i, req.duration, want)
		}
		req.release <- nil
	}

	// Attempt 9 opens the stream, starts a silence timer of 3*5s=15s, then Receive returns error.
	// Consume silence timer wait (canceled when Receive errors) and then retry wait (must reset to 3s).
	var gotResetWait time.Duration
	for {
		req := <-clock.requests
		if req.duration == 3*time.Second {
			gotResetWait = req.duration
			waitErr := errors.New("clock aborted")
			req.release <- waitErr
			err := <-finished
			if !errors.Is(err, waitErr) {
				t.Fatalf("Execute() error = %v, want %v", err, waitErr)
			}
			break
		}
		if req.duration != 15*time.Second {
			t.Fatalf("unexpected wait duration %v", req.duration)
		}
	}
	if gotResetWait != retryWait {
		t.Errorf("post-open wait = %v, want %v", gotResetWait, retryWait)
	}
}

func TestExecute_SilenceTimeoutUsesMinHeartbeatAndReopens(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	clock := createBlockingClock()
	var watches []*stubWatch
	var mu sync.Mutex
	secondOpened := make(chan struct{}, 1)

	hints := stubHints{
		watch: func(context.Context) (ports.Watch, error) {
			w := &stubWatch{
				heartbeat: 200 * time.Millisecond, // below minHeartbeat (1s) -> silence = 3 * 1s = 3s
				receive: func(rctx context.Context) (ports.HintEvent, error) {
					<-rctx.Done()
					return ports.HintEvent{}, rctx.Err()
				},
			}
			mu.Lock()
			watches = append(watches, w)
			count := len(watches)
			mu.Unlock()
			if count == 2 {
				secondOpened <- struct{}{}
			}
			return w, nil
		},
	}

	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints:   hints,
		SignIns: stubSignIns{},
		Clock:   clock,
		Jitter:  stubJitter{},
	})

	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	// First silence timer must be silenceBeats * minHeartbeat = 3s.
	silenceReq := <-clock.requests
	if silenceReq.duration != silenceBeats*minHeartbeat {
		t.Fatalf("silence wait = %v, want %v", silenceReq.duration, silenceBeats*minHeartbeat)
	}
	// Fire silence timeout.
	silenceReq.release <- nil

	// Retry wait after opened stream ended is retryWait (3s).
	retryReq := <-clock.requests
	if retryReq.duration != retryWait {
		t.Fatalf("retry wait = %v, want %v", retryReq.duration, retryWait)
	}
	retryReq.release <- nil

	<-secondOpened
	cancel()
	err := <-finished
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() error = %v, want context.Canceled", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(watches) != 2 || watches[0].getCloseCount() != 1 || watches[1].getCloseCount() != 1 {
		t.Errorf("watches opened=%d closeCounts=[%d, %d], want 2, [1, 1]", len(watches), watches[0].getCloseCount(), watches[1].getCloseCount())
	}
}

func TestExecute_JoinsCloseErrorOnCancel(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())

	closeErr := errors.New("close failed")
	opened := make(chan struct{}, 1)
	w := &stubWatch{
		heartbeat: 5 * time.Second,
		closeErr:  closeErr,
		receive: func(rctx context.Context) (ports.HintEvent, error) {
			select {
			case opened <- struct{}{}:
			default:
			}
			<-rctx.Done()
			return ports.HintEvent{}, rctx.Err()
		},
	}
	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints:   stubHints{watch: func(context.Context) (ports.Watch, error) { return w, nil }},
		SignIns: stubSignIns{},
		Clock:   createBlockingClock(),
		Jitter:  stubJitter{},
	})

	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	<-opened
	cancel()
	err := <-finished
	if !errors.Is(err, context.Canceled) || !errors.Is(err, closeErr) {
		t.Errorf("Execute() error = %v, want joined context.Canceled and %v", err, closeErr)
	}
}

func TestExecute_ReceivesHeartbeatAndHintEventsAndResetsSilence(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	clock := createBlockingClock()
	eventCh := make(chan ports.HintEvent, 2)
	waker := &stubWaker{notify: make(chan domain.VaultID, 2)}
	host := &stubHost{vaults: []domain.Vault{{ID: "vault-1"}}}
	links := &stubLinks{links: map[domain.VaultID]vaultlink.Link{
		"vault-1": {RemoteVaultID: "remote-1", ServerSeq: 1},
	}}

	w := &stubWatch{
		heartbeat: 4 * time.Second,
		receive: func(rctx context.Context) (ports.HintEvent, error) {
			select {
			case ev := <-eventCh:
				return ev, nil
			case <-rctx.Done():
				return ports.HintEvent{}, rctx.Err()
			}
		},
	}
	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints:   stubHints{watch: func(context.Context) (ports.Watch, error) { return w, nil }},
		SignIns: stubSignIns{},
		Host:    host,
		Links:   links,
		Waker:   waker,
		Clock:   clock,
		Jitter:  stubJitter{},
	})

	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	// Initial silence timer: 3 * 4s = 12s.
	firstSilence := <-clock.requests
	if firstSilence.duration != 12*time.Second {
		t.Fatalf("first silence = %v, want 12s", firstSilence.duration)
	}

	// Send heartbeat -> resets silence timer (starts second 12s timer), no wake.
	eventCh <- ports.HintEvent{}
	secondSilence := <-clock.requests
	if secondSilence.duration != 12*time.Second {
		t.Fatalf("second silence = %v, want 12s", secondSilence.duration)
	}
	if len(waker.getWoken()) != 0 {
		t.Fatalf("heartbeat woke %v, want none", waker.getWoken())
	}

	// Send real hint -> resets silence timer (starts third 12s timer) and wakes vault-1.
	eventCh <- ports.HintEvent{RemoteVaultID: "remote-1", Seq: 2}
	thirdSilence := <-clock.requests
	if thirdSilence.duration != 12*time.Second {
		t.Fatalf("third silence = %v, want 12s", thirdSilence.duration)
	}
	if woke := <-waker.notify; woke != "vault-1" {
		t.Errorf("woke = %q, want vault-1", woke)
	}

	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() error = %v, want context.Canceled", err)
	}
}

func TestExecute_AlreadyCanceledBeforeFirstOpenReturnsImmediately(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	clock := createAutoClock(nil)
	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints:   stubHints{watch: func(context.Context) (ports.Watch, error) { return nil, errors.New("canceled") }},
		SignIns: stubSignIns{},
		Clock:   clock,
		Jitter:  stubJitter{},
	})

	err := u.Execute(ctx)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("Execute(canceled) = %v, want context.Canceled", err)
	}
	if len(clock.getWaits()) != 0 {
		t.Errorf("clock waits = %v, want none", clock.getWaits())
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

func TestExecute_TerminalErrorCanceledWhileWaitingForSignInReturnsContextError(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())

	opened := make(chan struct{}, 1)
	u := NewWatchChanges(Deps{
		Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Hints: stubHints{watch: func(context.Context) (ports.Watch, error) {
			select {
			case opened <- struct{}{}:
			default:
			}
			return nil, session.ErrSyncNotChosen
		}},
		SignIns: stubSignIns{},
		Clock:   createAutoClock(nil),
		Jitter:  stubJitter{},
	})

	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	<-opened
	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Errorf("Execute() error = %v, want context.Canceled", err)
	}
}

func TestExecute_StreamThatEndsAtOnceKeepsTheBackoff(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	clock := createBlockingClock()
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		return &stubWatch{heartbeat: 5 * time.Second, receive: func(context.Context) (ports.HintEvent, error) {
			return ports.HintEvent{}, errors.New("stream ended")
		}}, nil
	}}
	u := NewWatchChanges(Deps{Hints: hints, SignIns: stubSignIns{}, Clock: clock, Jitter: stubJitter{}, Snapshot: &stubSnapshot{}})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()
	defer func() {
		cancel()
		if err := <-finished; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() error = %v, want context.Canceled", err)
		}
	}()

	var waits []time.Duration
	for len(waits) < 3 {
		req := <-clock.requests
		if req.duration != 15*time.Second {
			waits = append(waits, req.duration)
		}
		req.release <- nil
	}

	if want := []time.Duration{3 * time.Second, 6 * time.Second, 12 * time.Second}; !slices.Equal(waits, want) {
		t.Errorf("waits between opens of a stream that ends at once = %v, want %v", waits, want)
	}
}

func TestExecute_WaitsTheRetryAfterOfAServerThatLimitsTheOpen(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	clock := createBlockingClock()
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		return nil, session.RateLimitedError{RetryAfter: 4 * time.Minute, Cause: errors.New("too many calls")}
	}}
	u := NewWatchChanges(Deps{Hints: hints, SignIns: stubSignIns{}, Clock: clock, Jitter: stubJitter{}})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()
	defer func() {
		cancel()
		if err := <-finished; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() error = %v, want context.Canceled", err)
		}
	}()

	req := <-clock.requests
	req.release <- nil

	if req.duration != 4*time.Minute {
		t.Errorf("wait after a limited open = %v, want the 4m the server named", req.duration)
	}
}

type countedSignIns struct {
	mu    sync.Mutex
	next  chan struct{}
	count uint64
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

func TestExecute_OpenRefusedAfterItsOwnSignIn_OpensAgainOnlyAfterTheNextSignIn(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	signIns := &countedSignIns{mu: sync.Mutex{}, next: make(chan struct{}), count: 0}
	opens := make(chan struct{}, 8)
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		// The adapter signs in again once before it reports the refusal, and that sign-in succeeds.
		signIns.signIn()
		opens <- struct{}{}
		return nil, session.ErrUnauthenticated
	}}
	clock := createBlockingClock()
	u := NewWatchChanges(Deps{Hints: hints, SignIns: signIns, Clock: clock, Jitter: stubJitter{}})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()
	defer func() {
		cancel()
		if err := <-finished; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() error = %v, want context.Canceled", err)
		}
	}()

	<-opens
	select {
	case <-opens:
		t.Fatal("opened again at once after the open was refused for want of a session")
	case req := <-clock.requests:
		t.Fatalf("waited %v to open again, want to open only after the next sign-in", req.duration)
	case <-time.After(200 * time.Millisecond):
	}
	signIns.signIn()
	select {
	case <-opens:
	case <-time.After(5 * time.Second):
		t.Fatal("did not open again after the next sign-in")
	}
}

func TestExecute_OpenRefusedAfterItsOwnSignIn_OpensAgainAfterASignInThatFollowedIt(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	signIns := &countedSignIns{mu: sync.Mutex{}, next: make(chan struct{}), count: 0}
	opens := make(chan struct{}, 8)
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		opens <- struct{}{}
		if len(opens) > 1 {
			return nil, session.ErrUnauthenticated
		}
		// The open signs in once of its own, and a sign-in of the pass loop ends after it, before the refusal returns.
		signIns.signIn()
		signIns.signIn()
		return nil, session.ErrUnauthenticated
	}}
	u := NewWatchChanges(Deps{Hints: hints, SignIns: signIns, Clock: createBlockingClock(), Jitter: stubJitter{}})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()
	defer func() {
		cancel()
		if err := <-finished; !errors.Is(err, context.Canceled) {
			t.Errorf("Execute() error = %v, want context.Canceled", err)
		}
	}()

	<-opens
	select {
	case <-opens:
	case <-time.After(5 * time.Second):
		t.Fatal("did not open again with the session of the sign-in that followed the refused one")
	}
}

func TestWakeFor_TellsTheSnapshotAndWakesEveryVaultOnlyForAGrownHeadOrAChangedSubscription(t *testing.T) {
	t.Parallel()
	waker, snapshot, chain := &stubWaker{}, &stubSnapshot{}, &stubChain{}
	u := NewWatchChanges(Deps{Waker: waker, Snapshot: snapshot, Chain: chain})

	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}})
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}})
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{IsUsageChanged: true}})
	if waker.all != 1 || chain.wakes != 1 || len(snapshot.accounts) != 3 {
		t.Fatalf("wakes of every vault = %d, of the chain = %d, hints to the snapshot = %d, want 1, 1 and 3", waker.all, chain.wakes, len(snapshot.accounts))
	}

	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{IsEntitlementChanged: true}})
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 5}})
	u.wakeFor(t.Context(), ports.HintEvent{Share: &ports.ShareHint{ShareRootID: "ab", LogVersion: 2}})
	if waker.all != 4 || chain.wakes != 1 || len(snapshot.shares) != 1 {
		t.Errorf("wakes of every vault = %d, of the chain = %d, share hints = %d, want 4, 1 and 1", waker.all, chain.wakes, len(snapshot.shares))
	}
}

func TestWakeFor_TellsTheSnapshotThatAVaultHintChangedTheStoredBytes(t *testing.T) {
	t.Parallel()
	snapshot := &stubSnapshot{}
	u := NewWatchChanges(Deps{Host: &stubHost{}, Links: &stubLinks{}, Waker: &stubWaker{}, Snapshot: snapshot, Chain: &stubChain{}})

	u.wakeFor(t.Context(), ports.HintEvent{RemoteVaultID: "remote-a", Seq: 3})

	if len(snapshot.accounts) != 1 || !snapshot.accounts[0].IsUsageChanged {
		t.Errorf("hints to the snapshot = %+v, want one change of the stored bytes", snapshot.accounts)
	}
}

func TestWakeFor_OpensTheSnapshotOnlyOnceTheStreamSendsTheHeadsOfTheAccount(t *testing.T) {
	t.Parallel()
	snapshot := &stubSnapshot{}
	u := NewWatchChanges(Deps{Host: &stubHost{}, Links: &stubLinks{}, Waker: &stubWaker{}, Snapshot: snapshot, Chain: &stubChain{}})

	u.wakeFor(t.Context(), ports.HintEvent{RemoteVaultID: "remote-a", Seq: 3})
	if snapshot.opens != 0 {
		t.Fatalf("opens = %d after a hint of a vault alone, want none: a server that sends no hint of the account names no change of it", snapshot.opens)
	}

	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}})
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{ChainLength: 3}})

	if snapshot.opens != 1 {
		t.Errorf("opens = %d, want one at the heads of the account", snapshot.opens)
	}
}

func TestWakeFor_WakesEveryVaultOnceAtTheHeadsOfAStreamThatOpensAgain(t *testing.T) {
	t.Parallel()
	waker := &stubWaker{}
	u := NewWatchChanges(Deps{Waker: waker, Snapshot: &stubSnapshot{}, Chain: &stubChain{}})
	heads := ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}}

	u.wakeFor(t.Context(), heads)
	u.heads = laterHeadsUnread
	u.wakeFor(t.Context(), heads)
	u.wakeFor(t.Context(), heads)

	if waker.all != 1 || waker.allNow != 1 {
		t.Errorf("wakes of every vault = %d, at once %d; want 1 for the grown heads, then 1 at once for the stream that opened again", waker.all, waker.allNow)
	}
}

func TestRunOnce_CountsTheHeadsOfTheNextStreamAsTheFirstOnesAfterTheAccountIsDropped(t *testing.T) {
	t.Parallel()
	waker, chain, refused := &stubWaker{}, &stubChain{}, errors.New("open refused")
	u := NewWatchChanges(Deps{Waker: waker, Snapshot: &stubSnapshot{}, Chain: chain,
		Hints: stubHints{watch: func(context.Context) (ports.Watch, error) { return nil, refused }}})
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 9, ChainLength: 5}})

	u.DropAccount()
	if openErr, closeErr := u.runOnce(t.Context()); !errors.Is(openErr, refused) || closeErr != nil {
		t.Fatalf("runOnce = (%v, %v), want the refused open and no close", openErr, closeErr)
	}
	u.wakeFor(t.Context(), ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 2, ChainLength: 1}})

	if waker.all != 2 || waker.allNow != 0 || chain.wakes != 2 {
		t.Errorf("wakes of every vault = %d, at once %d, of the chain = %d; want 2, 0 and 2: the heads of the next account grew from none", waker.all, waker.allNow, chain.wakes)
	}
}

func TestExecute_WakesEveryVaultAtOnceWhenFirstStreamOpensAfterAFailedOpen(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waker := &stubWaker{}
	clock := createBlockingClock()
	headsSent := make(chan struct{})
	attempts := 0
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		attempts++
		if attempts == 1 {
			return nil, errors.New("offline at start")
		}
		sent := false
		return &stubWatch{
			heartbeat: time.Minute,
			receive: func(rctx context.Context) (ports.HintEvent, error) {
				if !sent {
					sent = true
					return ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}}, nil
				}
				close(headsSent)
				<-rctx.Done()
				return ports.HintEvent{}, rctx.Err()
			},
		}, nil
	}}
	u := NewWatchChanges(Deps{
		Hints: hints, SignIns: stubSignIns{}, Waker: waker, Snapshot: &stubSnapshot{}, Chain: &stubChain{},
		Clock: clock, Jitter: stubJitter{},
	})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	select {
	case req := <-clock.requests:
		req.release <- nil
	case <-time.After(5 * time.Second):
		t.Fatal("expected retry wait after the failed open")
	}

	select {
	case <-headsSent:
	case <-time.After(5 * time.Second):
		t.Fatal("first stream after the failed open did not deliver the account heads")
	}

	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() error = %v, want context.Canceled", err)
	}
	waker.mu.Lock()
	all, allNow := waker.all, waker.allNow
	waker.mu.Unlock()
	if allNow != 1 || all != 0 {
		t.Errorf("wakes of every vault = %d, at once %d; want 0 and 1 when the first stream opens after a failed open", all, allNow)
	}
}

func TestRunOnce_WakesEveryVaultAtOnceAtTheHeadsOfAStreamAfterOneThatSentThem(t *testing.T) {
	t.Parallel()
	waker, snapshot, ended := &stubWaker{}, &stubSnapshot{}, errors.New("stream ended")
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		return &stubWatch{heartbeat: time.Minute, receive: func(context.Context) (ports.HintEvent, error) { return ports.HintEvent{}, ended }}, nil
	}}
	u := NewWatchChanges(Deps{Hints: hints, Waker: waker, Snapshot: snapshot, Chain: &stubChain{}, Clock: createBlockingClock()})
	heads := ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}}
	u.wakeFor(t.Context(), heads)

	if openErr, closeErr := u.runOnce(t.Context()); openErr != nil || closeErr != nil {
		t.Fatalf("runOnce() = (%v, %v), want an open and a close without an error", openErr, closeErr)
	}
	u.wakeFor(t.Context(), heads)

	if waker.allNow != 1 || snapshot.opens != 2 {
		t.Errorf("wakes of every vault at once = %d, opens of the snapshot = %d; want 1 and 2: the heads of the next stream count as read again", waker.allNow, snapshot.opens)
	}
}

func TestExecute_WakesEveryVaultAtOnceAfterAReopenForACommitMadeWhileTheStreamWasDown(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	waker, clock, reopened := &stubWaker{}, createBlockingClock(), make(chan struct{})
	opens := 0
	// Both streams send the same heads: a commit to a vault changes neither the catalog nor the chain.
	hints := stubHints{watch: func(context.Context) (ports.Watch, error) {
		opens++
		isFirst, isSent := opens == 1, false
		return &stubWatch{heartbeat: time.Minute, receive: func(ctx context.Context) (ports.HintEvent, error) {
			if !isSent {
				isSent = true
				return ports.HintEvent{Account: &ports.AccountHint{CatalogVersion: 4, ChainLength: 2}}, nil
			}
			if isFirst {
				return ports.HintEvent{}, errors.New("stream ended")
			}
			close(reopened)
			<-ctx.Done()
			return ports.HintEvent{}, ctx.Err()
		}}, nil
	}}
	u := NewWatchChanges(Deps{
		Hints: hints, SignIns: stubSignIns{}, Waker: waker, Snapshot: &stubSnapshot{}, Chain: &stubChain{}, Clock: clock, Jitter: stubJitter{},
	})
	finished := make(chan error, 1)
	go func() { finished <- u.Execute(ctx) }()

	retry := clock.awaitWaitOf(t, retryWait)
	if _, allNow := waker.countAll(); allNow != 0 {
		t.Errorf("wakes at once before the stream opened again = %d, want none", allNow)
	}
	retry.release <- nil
	select {
	case <-reopened:
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not open again")
	}

	cancel()
	if err := <-finished; !errors.Is(err, context.Canceled) {
		t.Fatalf("Execute() = %v, want context.Canceled", err)
	}
	if all, allNow := waker.countAll(); all != 1 || allNow != 1 {
		t.Errorf("wakes of every vault = %d, at once %d; want 1 for the first heads and 1 at once after the reopen", all, allNow)
	}
}
