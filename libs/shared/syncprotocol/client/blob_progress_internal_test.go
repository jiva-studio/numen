package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"
)

type spyTimer struct {
	mu          sync.Mutex
	resetCount  int
	stopCount   int
	isActive    bool
	callback    func()
	lastResetTo time.Duration
}

func (s *spyTimer) Reset(d time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.isActive
	s.resetCount++
	s.isActive = true
	s.lastResetTo = d
	return was
}

func (s *spyTimer) Stop() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.isActive
	s.stopCount++
	s.isActive = false
	return was
}

type spyTimers struct {
	mu     sync.Mutex
	timers []*spyTimer
}

func (s *spyTimers) StartTimer(_ time.Duration, f func()) Timer {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := &spyTimer{isActive: true, callback: f}
	s.timers = append(s.timers, t)
	return t
}

type stubReadCloser struct {
	readFn  func([]byte) (int, error)
	closeFn func() error
}

func (s stubReadCloser) Read(p []byte) (int, error) {
	if s.readFn == nil {
		return 0, io.EOF
	}
	return s.readFn(p)
}

func (s stubReadCloser) Close() error {
	if s.closeFn == nil {
		return nil
	}
	return s.closeFn()
}

func TestProgressTimer_StopPreventsFutureTouchReset(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	_, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)

	pt := newProgressTimer(timers, time.Second, cancel)
	st := timers.timers[0]
	pt.startDeadline(timers, time.Minute)
	deadline := timers.timers[1]

	pt.stop()
	if deadline.stopCount != 1 || deadline.isActive {
		t.Errorf("the upload deadline remained active after stop")
	}
	if st.stopCount != 1 || st.isActive {
		t.Fatalf("after stop: stopCount=%d isActive=%v, want 1 and false", st.stopCount, st.isActive)
	}

	pt.touch()
	if st.resetCount != 0 || st.isActive {
		t.Errorf("touch after stop: resetCount=%d isActive=%v, want 0 and false", st.resetCount, st.isActive)
	}
}

func TestReadStall(t *testing.T) {
	t.Parallel()
	otherErr := errors.New("network error")

	stalledCtx, cancelStalled := context.WithCancelCause(t.Context())
	cancelStalled(ErrTransferStalled)

	otherCtx, cancelOther := context.WithCancelCause(t.Context())
	cancelOther(errors.New("user cancel"))

	if got := readStall(stalledCtx, nil); got != nil {
		t.Errorf("stalled ctx with nil err: got %v, want nil", got)
	}
	if got := readStall(stalledCtx, otherErr); !errors.Is(got, ErrTransferStalled) {
		t.Errorf("stalled ctx with err: got %v, want ErrTransferStalled", got)
	}
	if got := readStall(otherCtx, otherErr); !errors.Is(got, otherErr) {
		t.Errorf("non-stalled ctx with err: got %v, want %v", got, otherErr)
	}
	if got := readStall(t.Context(), otherErr); !errors.Is(got, otherErr) {
		t.Errorf("active ctx with err: got %v, want %v", got, otherErr)
	}
}

func TestProgressRequestBody_TouchesOnlyOnPositiveReadAndPropagatesCloseError(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	_, cancel := context.WithCancelCause(t.Context())
	defer cancel(nil)
	pt := newProgressTimer(timers, time.Second, cancel)
	st := timers.timers[0]

	closeErr := errors.New("close failed")
	calls := 0
	body := &progressRequestBody{
		source: stubReadCloser{
			readFn: func(p []byte) (int, error) {
				calls++
				if calls == 1 {
					return 0, nil
				}
				p[0] = 'x'
				return 1, nil
			},
			closeFn: func() error { return closeErr },
		},
		timer: pt,
	}

	buf := make([]byte, 4)
	n, err := body.Read(buf)
	if n != 0 || err != nil {
		t.Fatalf("first read: n=%d err=%v, want 0, nil", n, err)
	}
	if st.resetCount != 0 {
		t.Errorf("0-byte read touched timer %d times, want 0", st.resetCount)
	}

	n, err = body.Read(buf)
	if n != 1 || err != nil {
		t.Fatalf("second read: n=%d err=%v, want 1, nil", n, err)
	}
	if st.resetCount != 1 {
		t.Errorf("1-byte read touched timer %d times, want 1", st.resetCount)
	}

	if err := body.Close(); !errors.Is(err, closeErr) {
		t.Errorf("Close() = %v, want %v", err, closeErr)
	}
}

func TestProgressResponseBody_ReadAndClose(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	ctx, cancel := context.WithCancelCause(t.Context())
	pt := newProgressTimer(timers, time.Second, cancel)
	st := timers.timers[0]

	closeErr := errors.New("resp close failed")
	readErr := errors.New("read failed")
	step := 0
	causeReads := 0
	body := &progressResponseBody{
		source: stubReadCloser{
			readFn: func(p []byte) (int, error) {
				step++
				switch step {
				case 1:
					return 0, nil
				case 2:
					p[0] = 'a'
					return 1, nil
				case 3:
					cancel(ErrTransferStalled)
					return 1, nil
				case 4:
					return 0, io.EOF
				default:
					return 0, readErr
				}
			},
			closeFn: func() error { return closeErr },
		},
		timer: pt,
		getCause: func() error {
			causeReads++
			return context.Cause(ctx)
		},
		cancel: cancel,
	}

	buf := make([]byte, 4)
	// Step 1: 0 bytes, nil err -> no touch.
	if n, err := body.Read(buf); n != 0 || err != nil || st.resetCount != 0 {
		t.Errorf("step 1: n=%d err=%v resets=%d", n, err, st.resetCount)
	}
	// Step 2: 1 byte, nil err -> 1 touch.
	if n, err := body.Read(buf); n != 1 || err != nil || st.resetCount != 1 {
		t.Errorf("step 2: n=%d err=%v resets=%d", n, err, st.resetCount)
	}
	// Step 3: 1 byte, nil err even after stall cancel -> returns nil, not ErrTransferStalled.
	if n, err := body.Read(buf); n != 1 || err != nil {
		t.Errorf("step 3: n=%d err=%v, want 1, nil", n, err)
	}
	// Step 4: io.EOF even after stall cancel -> returns io.EOF, not ErrTransferStalled.
	if n, err := body.Read(buf); n != 0 || !errors.Is(err, io.EOF) {
		t.Errorf("step 4: n=%d err=%v, want 0, io.EOF", n, err)
	}
	if causeReads != 0 {
		t.Errorf("successful reads and EOF queried the cancellation cause %d times, want zero", causeReads)
	}
	// Step 5: non-EOF error after stall cancel -> returns ErrTransferStalled.
	if n, err := body.Read(buf); n != 0 || !errors.Is(err, ErrTransferStalled) {
		t.Errorf("step 5: n=%d err=%v, want 0, ErrTransferStalled", n, err)
	}
	if causeReads != 1 {
		t.Errorf("the read error queried the cancellation cause %d times, want one", causeReads)
	}

	// Close stops timer, cancels context, and returns source close error.
	ctx2, cancel2 := context.WithCancelCause(t.Context())
	pt2 := newProgressTimer(timers, time.Second, cancel2)
	st2 := timers.timers[1]
	body2 := &progressResponseBody{
		source:   stubReadCloser{closeFn: func() error { return closeErr }},
		timer:    pt2,
		getCause: func() error { return context.Cause(ctx2) },
		cancel:   cancel2,
	}
	if err := body2.Close(); !errors.Is(err, closeErr) {
		t.Errorf("Close() = %v, want %v", err, closeErr)
	}
	if st2.stopCount != 1 {
		t.Errorf("Close did not stop timer: stopCount=%d", st2.stopCount)
	}
	if ctx2.Err() == nil {
		t.Error("Close did not cancel response context")
	}
}

func TestProgressResponseBody_PreservesCallerCancellationWhenTimerFiresLater(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	callerCtx, callerCancel := context.WithCancel(t.Context())
	ctx, cancel := context.WithCancelCause(callerCtx)
	defer cancel(nil)

	pt := newProgressTimer(timers, time.Second, cancel)
	st := timers.timers[0]
	body := &progressResponseBody{
		source: stubReadCloser{
			readFn: func([]byte) (int, error) {
				return 0, context.Canceled
			},
		},
		timer:    pt,
		getCause: func() error { return context.Cause(ctx) },
		cancel:   cancel,
	}

	callerCancel()
	st.callback()

	if _, err := body.Read(make([]byte, 4)); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read() after caller cancel + late timer = %v, want context.Canceled", err)
	}
}

func TestProgressTransport_NoBodyAndErrorCleanup(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	boom := errors.New("dial failed")
	var capturedReq *http.Request
	pt := progressTransport{
		next: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			capturedReq = r
			return nil, boom
		}),
		idle:   time.Second,
		timers: timers,
	}

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://storage.example.org/blob", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := pt.RoundTrip(req)
	if resp != nil {
		defer func() {
			if closeErr := resp.Body.Close(); closeErr != nil {
				t.Errorf("close body: %v", closeErr)
			}
		}()
	}
	if resp != nil || !errors.Is(err, boom) {
		t.Fatalf("RoundTrip = (%v, %v), want (nil, %v)", resp, err, boom)
	}
	if capturedReq.Body != http.NoBody {
		t.Errorf("http.NoBody was wrapped as %T", capturedReq.Body)
	}
	if timers.timers[0].stopCount != 1 {
		t.Errorf("timer was not stopped on RoundTrip error: stopCount=%d", timers.timers[0].stopCount)
	}
	if capturedReq.Context().Err() == nil {
		t.Error("request context was not canceled on RoundTrip error")
	}
}

func TestProgressTransportStopsBothUploadTimersOnFailure(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	failure := errors.New("upload failed")
	transport := progressTransport{
		next: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, failure }),
		idle: time.Second, timers: timers,
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPut, "https://storage.example.org/blob", http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(req)
	if response != nil {
		if closeErr := response.Body.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	}
	if response != nil || !errors.Is(err, failure) {
		t.Fatalf("upload = (%v, %v), want the transport error", response, err)
	}
	if len(timers.timers) != 2 || timers.timers[0].isActive || timers.timers[1].isActive {
		t.Error("the idle timer and upload deadline must both stop on failure")
	}
}

func TestGetUploadDeadline_GrowsWithTheSizeBetweenAMinuteAndAnHour(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size int64
		want time.Duration
	}{
		{-(64 << 10), time.Minute},
		{0, time.Minute},
		{minUploadRate - 1, time.Minute},
		{64 << 20, time.Minute + 1024*time.Second},
		{1 << 40, time.Hour},
	} {
		if got := getUploadDeadline(tc.size); got != tc.want {
			t.Errorf("getUploadDeadline(%d) = %v, want %v", tc.size, got, tc.want)
		}
	}
}

func TestProgressTransportReportsAStalledResponseRead(t *testing.T) {
	t.Parallel()
	timers := &spyTimers{}
	transport := progressTransport{
		next: roundTripFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusOK, Body: stubReadCloser{readFn: func([]byte) (int, error) {
				return 0, context.Canceled
			}}}, nil
		}),
		idle: time.Second, timers: timers,
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://storage.example.org/blob", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := transport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := response.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	timers.timers[0].callback()
	if _, err := response.Body.Read(make([]byte, 1)); !errors.Is(err, ErrTransferStalled) {
		t.Errorf("Read = %v, want ErrTransferStalled", err)
	}
}

func TestGetDrainTime_GrowsWithTheSizeUpToTwentySeconds(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		size int64
		want time.Duration
	}{
		{-1, 0},
		{8191, 0},
		{8192, time.Second},
		{20 * 8192, 20 * time.Second},
		{64 << 20, 20 * time.Second},
	} {
		if got := getDrainTime(tc.size); got != tc.want {
			t.Errorf("getDrainTime(%d) = %v, want %v", tc.size, got, tc.want)
		}
	}
}
