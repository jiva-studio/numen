package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"sync"
	"time"
)

// ErrTransferStalled means a transfer of a blob moved no byte for the idle time of the client, or an upload ran
// past the deadline of its size.
var ErrTransferStalled = errors.New("the transfer of a blob stalled")

const (
	minUploadDeadline = time.Minute
	maxUploadDeadline = time.Hour
	minUploadRate     = 64 << 10
)

// maxDrainTime and minDrainRate bound how long the bytes of an upload take from the socket buffer to the storage.
const (
	maxDrainTime = 20 * time.Second
	minDrainRate = 8 << 10
)

func getUploadDeadline(size int64) time.Duration {
	// gomutants:disable-next-line CONDITIONALS_BOUNDARY,INTEGER_DECREMENT,INTEGER_INCREMENT reason="sizes from minus one to one divide to zero seconds and give the minimum deadline"
	if size <= 0 {
		return minUploadDeadline
	}
	return min(maxUploadDeadline, minUploadDeadline+time.Duration(size/minUploadRate)*time.Second)
}

func getDrainTime(size int64) time.Duration {
	// gomutants:disable-next-line INTEGER_DECREMENT,INTEGER_INCREMENT reason="clamping to minus one or one still gives zero seconds for sizes at or below one byte"
	return min(maxDrainTime, time.Duration(max(size, 0)/minDrainRate)*time.Second)
}

// Timer is a started timer of a Timers.
type Timer interface {
	Reset(d time.Duration) bool
	Stop() bool
}

// Timers starts the timers that end a transfer which moves no byte for the idle time.
type Timers interface {
	StartTimer(d time.Duration, f func()) Timer
}

type systemTimers struct{}

func (systemTimers) StartTimer(d time.Duration, f func()) Timer { return time.AfterFunc(d, f) }

// progressTimer cancels a transfer that moves no byte for its idle time, and an upload that runs past its deadline.
type progressTimer struct {
	idle     time.Duration
	timer    Timer
	deadline Timer
	cancel   context.CancelCauseFunc
	mu       sync.Mutex
	isDone   bool
}

func newProgressTimer(timers Timers, idle time.Duration, cancel context.CancelCauseFunc) *progressTimer {
	t := &progressTimer{idle: idle, cancel: cancel, mu: sync.Mutex{}, isDone: false, timer: nil, deadline: nil}
	t.timer = timers.StartTimer(idle, func() { cancel(ErrTransferStalled) })
	return t
}

func (t *progressTimer) touch() {
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.isDone {
		t.timer.Reset(t.idle)
	}
}

func (t *progressTimer) startDeadline(timers Timers, d time.Duration) {
	deadline := timers.StartTimer(d, func() { t.cancel(ErrTransferStalled) })
	t.mu.Lock()
	defer t.mu.Unlock()
	t.deadline = deadline
}

func (t *progressTimer) stop() {
	t.mu.Lock()
	t.isDone = true
	timer, deadline := t.timer, t.deadline
	t.mu.Unlock()
	timer.Stop()
	if deadline != nil {
		deadline.Stop()
	}
}

func readStall(ctx context.Context, err error) error {
	return classifyStall(context.Cause(ctx), err)
}

func classifyStall(cause, err error) error {
	if err != nil && errors.Is(cause, ErrTransferStalled) {
		return ErrTransferStalled
	}
	return err
}

type progressRequestBody struct {
	source io.ReadCloser
	timer  *progressTimer
}

func (b *progressRequestBody) Read(p []byte) (int, error) {
	n, err := b.source.Read(p)
	if n > 0 {
		b.timer.touch()
	}
	return n, err
}

func (b *progressRequestBody) Close() error { return b.source.Close() }

type progressResponseBody struct {
	source   io.ReadCloser
	timer    *progressTimer
	getCause func() error
	cancel   context.CancelCauseFunc
}

func (b *progressResponseBody) Read(p []byte) (int, error) {
	n, err := b.source.Read(p)
	if n > 0 {
		b.timer.touch()
	}
	if err != nil && !errors.Is(err, io.EOF) {
		err = classifyStall(b.getCause(), err)
	}
	return n, err
}

func (b *progressResponseBody) Close() error {
	b.timer.stop()
	err := b.source.Close()
	b.cancel(nil)
	return err
}

type progressTransport struct {
	next   http.RoundTripper
	idle   time.Duration
	timers Timers
}

func (p progressTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	ctx, cancel := context.WithCancelCause(request.Context())
	idle := p.idle
	if request.Method == http.MethodPut {
		idle += getDrainTime(request.ContentLength)
	}
	timer := newProgressTimer(p.timers, idle, cancel)
	request = request.WithContext(ctx)
	if request.Method == http.MethodPut {
		timer.startDeadline(p.timers, getUploadDeadline(request.ContentLength))
	}
	if request.Body != nil && request.Body != http.NoBody {
		request.Body = &progressRequestBody{source: request.Body, timer: timer}
	}
	response, err := p.next.RoundTrip(request)
	if err != nil {
		timer.stop()
		stalled := readStall(ctx, err)
		cancel(nil)
		return nil, stalled
	}
	response.Body = &progressResponseBody{
		source:   response.Body,
		timer:    timer,
		getCause: func() error { return context.Cause(ctx) },
		cancel:   cancel,
	}
	return response, nil
}
