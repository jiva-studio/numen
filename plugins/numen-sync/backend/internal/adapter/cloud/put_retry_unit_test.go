package cloud

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/numen-sync/backend/domain/transfer"
)

// answeringClock is a clock whose waits end at once with the error it holds, whatever the context.
type answeringClock struct {
	now     time.Time
	waitErr error
	waits   int
}

func (c *answeringClock) Now() time.Time { return c.now }

func (c *answeringClock) Wait(context.Context, time.Duration) error {
	c.waits++
	return c.waitErr
}

func newRetryAPI(clock *answeringClock) *BlobAPI {
	return NewBlobAPI(Config{Address: "http://127.0.0.1:1", HTTP: &http.Client{}, Token: func() string { return "session-token" }, Clock: clock, Jitter: unitJitter{}})
}

// countedPuts is a storage that answers each put with the error of its turn, the last one again after the list ends.
type countedPuts struct {
	puts   int
	errors []error
}

func (p *countedPuts) put() error {
	p.puts++
	return p.errors[min(p.puts, len(p.errors))-1]
}

func TestBlobAPI_ReturnsTheFaultAndTheFailedWaitWithoutSendingAgain(t *testing.T) {
	t.Parallel()
	rejected := errors.New("the wait was rejected")
	clock := &answeringClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC), waitErr: rejected}
	fault := transfer.StorageError{Status: http.StatusServiceUnavailable, Code: "", Cause: errors.New("the storage is busy")}
	storage := &countedPuts{errors: []error{fault, nil}}

	err := newRetryAPI(clock).retryStorage(t.Context(), time.Time{}, storage.put)

	if !errors.Is(err, rejected) || storage.puts != 1 {
		t.Errorf("retryStorage = %v after %d puts, want the fault joined with the rejected wait after 1 put", err, storage.puts)
	}
}

func TestBlobAPI_DoesNotSendAgainOnceTheContextEnded(t *testing.T) {
	t.Parallel()
	clock := &answeringClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	fault := transfer.StorageError{Status: http.StatusServiceUnavailable, Code: "", Cause: errors.New("the storage is busy")}
	storage := &countedPuts{errors: []error{fault, nil}}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	err := newRetryAPI(clock).retryStorage(ctx, time.Time{}, storage.put)

	if err == nil || storage.puts != 1 || clock.waits != 0 {
		t.Errorf("retryStorage = %v after %d puts and %d waits, want the fault after 1 put and no wait", err, storage.puts, clock.waits)
	}
}

func TestBlobAPI_SendsAgainAfterAFailureOfTheConnection(t *testing.T) {
	t.Parallel()
	clock := &answeringClock{now: time.Date(2026, time.December, 10, 12, 0, 0, 0, time.UTC)}
	storage := &countedPuts{errors: []error{errors.New("connection reset by peer"), nil}}

	err := newRetryAPI(clock).retryStorage(t.Context(), time.Time{}, storage.put)

	if err != nil || storage.puts != 2 {
		t.Errorf("retryStorage = %v after %d puts, want success on the second put", err, storage.puts)
	}
}
