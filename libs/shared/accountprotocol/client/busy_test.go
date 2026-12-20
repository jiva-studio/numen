package client_test

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/accountprotocol"
	accountclient "github.com/jiva-studio/numen/libs/shared/accountprotocol/client"
)

func TestBusyTransport_ReturnsTheRetryAfterOfAServerThatRefusesCallsForNow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(accountprotocol.HeaderRetryAfter, "5")
		http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	busy := &http.Client{Transport: accountclient.BusyTransport{Next: server.Client().Transport}}

	_, err := accountclient.NewAccountClient(server.URL, busy, func() string { return "token" }).GetAccountChain(t.Context())

	limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](err)
	if !isLimited || limited.RetryAfter != 5*time.Second {
		t.Fatalf("GetAccountChain of a busy server = %v, want a RateLimitedError of 5s", err)
	}
	if errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("GetAccountChain of a busy server = %v, want it not unreachable", err)
	}
}

func TestBusyTransport_ReportsAServerThatIsDownAsUnreachable(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	busy := &http.Client{Transport: accountclient.BusyTransport{Next: server.Client().Transport}}

	_, err := accountclient.NewAccountClient(server.URL, busy, func() string { return "token" }).GetAccountChain(t.Context())

	if !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("GetAccountChain of a server down with no Retry-After = %v, want ErrUnreachable", err)
	}
}

func TestBusyTransport_SendsThroughTheDefaultTransportWhenItHasNone(t *testing.T) {
	stub, address := serveStub(t, accountprotocol.Version)
	stub.chain = []byte("chain-of-the-account")
	busy := &http.Client{Transport: accountclient.BusyTransport{}}

	chain, err := accountclient.NewAccountClient(address, busy, func() string { return "token" }).GetAccountChain(t.Context())

	if err != nil || string(chain) != "chain-of-the-account" {
		t.Errorf("GetAccountChain = %q, %v, want the chain of the account", chain, err)
	}
}

func TestBusyTransport_ReturnsTheFailureOfTheNextTransport(t *testing.T) {
	connectionFailure := &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}
	busy := &http.Client{Transport: accountclient.BusyTransport{Next: failingTransport{err: connectionFailure}}}

	_, err := accountclient.NewAccountClient("http://127.0.0.1", busy, func() string { return "token" }).GetAccountChain(t.Context())

	if !errors.Is(err, syscall.ECONNREFUSED) || !errors.Is(err, accountprotocol.ErrUnreachable) {
		t.Errorf("GetAccountChain over a failed connection = %v, want ErrUnreachable with the connection error", err)
	}
}
