package client_test

import (
	"bytes"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"syscall"
	"testing"
	"time"

	"connectrpc.com/connect"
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

func newDeletionAnswer(state string) error {
	answer := connect.NewError(connect.CodeUnavailable, errors.New("account deletion in progress"))
	answer.Meta().Set(accountprotocol.HeaderRetryAfter, "30")
	if state != "" {
		answer.Meta().Set(accountprotocol.HeaderDeletionState, state)
	}
	return answer
}

func TestBusyTransport_ReadsADeletionTheServerAnswersAsPendingAsDeleted(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	stub.fail = newDeletionAnswer("pending")
	busy := &http.Client{Transport: accountclient.BusyTransport{}}

	err := accountclient.NewAccountClient(address, busy, func() string { return "token" }).DeleteAccount(t.Context(), bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{8}, 64))

	if err != nil {
		t.Errorf("DeleteAccount the server answers as pending = %v, want no error", err)
	}
}

func TestBusyTransport_ReadsAnUnavailableDeletionWithoutThePendingStateAsBusy(t *testing.T) {
	t.Parallel()
	stub, address := serveStub(t, accountprotocol.Version)
	stub.fail = newDeletionAnswer("")
	busy := &http.Client{Transport: accountclient.BusyTransport{}}

	err := accountclient.NewAccountClient(address, busy, func() string { return "token" }).DeleteAccount(t.Context(), bytes.Repeat([]byte{1}, 16), bytes.Repeat([]byte{8}, 64))

	if limited, isLimited := errors.AsType[accountprotocol.RateLimitedError](err); !isLimited || limited.RetryAfter != 30*time.Second {
		t.Errorf("DeleteAccount of a busy server = %v, want a RateLimitedError of 30s", err)
	}
}

func TestBusyTransport_KeepsTheRequestIDOfTheBusyAnswer(t *testing.T) {
	t.Parallel()
	for _, status := range []int{http.StatusTooManyRequests, http.StatusServiceUnavailable} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set(accountprotocol.HeaderRetryAfter, "5")
			w.Header().Set(accountprotocol.HeaderRequestID, requestID)
			http.Error(w, "too many requests at once", status)
		}))
		t.Cleanup(server.Close)
		busy := &http.Client{Transport: accountclient.BusyTransport{Next: server.Client().Transport}}

		_, err := accountclient.NewAccountClient(server.URL, busy, func() string { return "token" }).GetAccountChain(t.Context())

		if got := getRequestID(err); got != requestID {
			t.Errorf("request id of a busy answer %d = %q, want %q", status, got, requestID)
		}
	}
}

func TestBusyTransport_ReadsABusyRelayAsRateLimitedWithTheWaitOfTheServer(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set(accountprotocol.HeaderRetryAfter, "30")
		http.Error(w, "too many requests at once", http.StatusServiceUnavailable)
	}))
	t.Cleanup(server.Close)
	busy := &http.Client{Transport: accountclient.BusyTransport{Next: server.Client().Transport}}

	_, err := accountclient.NewLinkClient(server.URL, busy).WaitMessages(t.Context(), make([]byte, 16), accountclient.LinkSideScanner, 0, time.Second)

	if !errors.Is(err, accountprotocol.ErrRateLimited) {
		t.Errorf("WaitMessages of a busy relay = %v, want ErrRateLimited", err)
	}
	if limited, ok := errors.AsType[accountprotocol.RateLimitedError](err); !ok || limited.RetryAfter != 30*time.Second {
		t.Errorf("WaitMessages of a busy relay = %v, want RateLimitedError after 30 seconds", err)
	}
}
