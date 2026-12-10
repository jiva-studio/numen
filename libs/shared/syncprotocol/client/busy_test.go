package client_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/syncprotocol"
	syncclient "github.com/jiva-studio/numen/libs/shared/syncprotocol/client"
)

func TestBusyTransport_ReturnsTheRetryAfterOfAServerThatRefusesCallsForNow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(syncprotocol.HeaderRetryAfter, "5")
		http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	busy := &http.Client{Transport: syncclient.BusyTransport{Next: server.Client().Transport}}

	_, err := syncclient.NewCatalogClient(server.URL, busy, func() string { return "token" }).GetVaultUsage(t.Context())

	limited, isLimited := errors.AsType[syncprotocol.RateLimitedError](err)
	if !isLimited || limited.RetryAfter != 5*time.Second {
		t.Fatalf("GetVaultUsage of a busy server = %v, want a RateLimitedError of 5s", err)
	}
	if errors.Is(err, syncprotocol.ErrUnreachable) {
		t.Errorf("GetVaultUsage of a busy server = %v, want it not unreachable", err)
	}
}

func TestBusyTransport_ReportsAServerThatIsDownAsUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	busy := &http.Client{Transport: syncclient.BusyTransport{Next: server.Client().Transport}}

	_, err := syncclient.NewCatalogClient(server.URL, busy, func() string { return "token" }).GetVaultUsage(t.Context())

	if !errors.Is(err, syncprotocol.ErrUnreachable) {
		t.Errorf("GetVaultUsage of a server down with no Retry-After = %v, want ErrUnreachable", err)
	}
}
