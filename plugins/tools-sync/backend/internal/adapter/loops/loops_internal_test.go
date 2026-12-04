package loops

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"
)

func TestNewStreamHTTP_Timeouts(t *testing.T) {
	t.Parallel()
	client := NewStreamHTTP(2 * time.Second)
	transport, ok := client.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("Transport = %T, want *http.Transport", client.Transport)
	}
	if transport.TLSHandshakeTimeout != 10*time.Second {
		t.Errorf("TLSHandshakeTimeout = %v, want 10s", transport.TLSHandshakeTimeout)
	}
	if transport.ResponseHeaderTimeout != 2*time.Second {
		t.Errorf("ResponseHeaderTimeout = %v, want 2s", transport.ResponseHeaderTimeout)
	}
}

func TestNewRandom_ReadsBytes(t *testing.T) {
	t.Parallel()
	reader := NewRandom()
	if reader == nil {
		t.Fatal("NewRandom() = nil")
	}
	buf := make([]byte, 8)
	if n, err := io.ReadFull(reader, buf); err != nil || n != 8 {
		t.Errorf("ReadFull = (%d, %v), want (8, nil)", n, err)
	}
}

func TestWakes_DeliversAndDropsWhenFull(t *testing.T) {
	t.Parallel()
	wakes := NewWakes(1)
	wakes.Wake("v1")
	wakes.Wake("v2")

	select {
	case got := <-wakes.WatchVaults():
		if got != "v1" {
			t.Errorf("WatchVaults() = %q, want v1", got)
		}
	default:
		t.Fatal("WatchVaults() had no wake queued")
	}

	select {
	case extra := <-wakes.WatchVaults():
		t.Errorf("WatchVaults() unexpectedly delivered %q", extra)
	default:
	}
}

func TestSupervisor_ConfigureEmptyAddressStopsWithoutStarting(t *testing.T) {
	t.Parallel()
	var starts atomic.Int64
	supervisor := NewSupervisor(func(_ context.Context, address string) (string, map[string]func(context.Context) error) {
		starts.Add(1)
		return address, nil
	})
	t.Cleanup(supervisor.Stop)

	supervisor.Configure("first", "a")
	supervisor.Configure("", "")

	if got := starts.Load(); got != 1 {
		t.Errorf("starts = %d, want 1", got)
	}
	if _, isStarted := supervisor.Get(); isStarted {
		t.Error("isStarted = true after empty address, want false")
	}
}

type countingLogHandler struct {
	count *atomic.Int64
}

func (h countingLogHandler) Enabled(context.Context, slog.Level) bool { return true }
func (h countingLogHandler) Handle(context.Context, slog.Record) error {
	h.count.Add(1)
	return nil
}
func (h countingLogHandler) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h countingLogHandler) WithGroup(string) slog.Handler      { return h }

func TestReport_LogsOnlyWhenContextIsActive(t *testing.T) {
	var logged atomic.Int64
	prev := slog.Default()
	slog.SetDefault(slog.New(countingLogHandler{count: &logged}))
	t.Cleanup(func() { slog.SetDefault(prev) })

	canceledCtx, cancel := context.WithCancel(t.Context())
	cancel()
	report(canceledCtx, "sync", context.Canceled)
	if got := logged.Load(); got != 0 {
		t.Errorf("logged %d warnings for canceled context, want 0", got)
	}

	report(t.Context(), "sync", errors.New("unexpected stop"))
	if got := logged.Load(); got != 1 {
		t.Errorf("logged %d warnings for active context, want 1", got)
	}
}
