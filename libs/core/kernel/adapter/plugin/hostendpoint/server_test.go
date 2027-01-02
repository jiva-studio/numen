package hostendpoint

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

func TestServerAvailabilityByAccountService(t *testing.T) {
	operations := &accountOperations{}
	callers := newCallers().asCallers()
	for _, accounts := range []AccountCalls{
		{Account: operations}, {Setup: operations}, {Link: &linkRecorder{}}, {Chain: chainError{}},
	} {
		server := NewServer(Address, callers, accounts)
		if !server.hasServices() {
			t.Errorf("account service %T %T %T %T unavailable", accounts.Account, accounts.Setup, accounts.Link, accounts.Chain)
		}
	}
}

func TestServerAvailabilityBySearchService(t *testing.T) {
	fake := newCallers()
	server := NewServer(Address, fake.asCallers(), AccountCalls{})
	if server.hasServices() {
		t.Fatal("empty server reports services")
	}
	fake.search = &SearchAccess{}
	if !server.hasServices() {
		t.Error("search service unavailable")
	}
}

func TestServerOpenReusesPortAndCloseClearsIt(t *testing.T) {
	server := NewServer(Address, newCallers().asCallers(), AccountCalls{Account: &accountOperations{}})
	port, err := server.Open(t.Context())
	if err != nil || port <= 0 {
		t.Fatalf("port = %d, error = %v", port, err)
	}
	t.Cleanup(func() {
		if err := server.Close(context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})
	if got := server.GetPort(); got != port {
		t.Errorf("GetPort() = %d, want %d", got, port)
	}
	again, err := server.Open(t.Context())
	if err != nil || again != port {
		t.Errorf("second port = %d, error = %v, want %d", again, err, port)
	}
	if err := server.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := server.GetPort(); got != 0 {
		t.Errorf("after close: port = %d, want 0", got)
	}
}

func TestServerOpenFailureReturnsZeroPort(t *testing.T) {
	server := NewServer("localhost:0", newCallers().asCallers(), AccountCalls{Account: &accountOperations{}})
	port, err := server.Open(t.Context())
	if port != 0 || !errors.Is(err, errNotLoopback) {
		t.Errorf("port = %d, error = %v, want 0 and loopback error", port, err)
	}
}

type endpointError struct{ err error }

func (e endpointError) GetPort() int                { return 1 }
func (e endpointError) Close(context.Context) error { return e.err }
func (e endpointError) ClearPluginTasks(string)     {}

func TestServerClosePropagatesEndpointError(t *testing.T) {
	failure := errors.New("shutdown failure")
	server := NewServer(Address, newCallers().asCallers(), AccountCalls{})
	server.endpoint = endpointError{err: failure}
	if err := server.Close(t.Context()); !errors.Is(err, failure) {
		t.Errorf("close = %v, want shutdown failure", err)
	}
}

func TestServerClearPluginResetsOnlyItsTaskLeases(t *testing.T) {
	fake := newCallers()
	server := NewServer(Address, fake.asCallers(), AccountCalls{})
	host := &Endpoint{callers: server.callers}
	server.endpoint = host
	host.tasks.hold(fake, "md.numen.a", "token-a", "scan", plugin.Holder{})
	host.tasks.hold(fake, "md.numen.b", "token-b", "scan", plugin.Holder{})
	server.ClearPlugin("md.numen.a")
	host.tasks.release(fake, "md.numen.a", "scan")
	host.tasks.release(fake, "md.numen.b", "scan")
	if got := fake.getAcquireCount("md.numen.a"); got != 1 {
		t.Errorf("releases after clearing tasks = %d, want none", 1-got)
	}
	if got := fake.getAcquireCount("md.numen.b"); got != 0 {
		t.Errorf("other plugin leases = %d, want 0", got)
	}
	server.endpoint = nil
	server.ClearPlugin("md.numen.a")
}
