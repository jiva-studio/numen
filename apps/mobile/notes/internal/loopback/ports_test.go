package loopback_test

import (
	"errors"
	"net"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
)

func openPorts(t *testing.T) (ports *loopback.Ports, listeners *[]net.Listener) {
	t.Helper()
	listeners = &[]net.Listener{}
	t.Cleanup(func() {
		for _, listener := range *listeners {
			if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}
		}
	})
	page, err := loopback.Listen(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := page.Close(); err != nil {
			t.Error(err)
		}
	})
	return loopback.NewPorts(page.Port, func(listener net.Listener) { *listeners = append(*listeners, listener) }), listeners
}

func TestPortsOpenOnTheLoopbackAddressInOrder(t *testing.T) {
	ports, listeners := openPorts(t)

	first, err := ports.Open(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ports.Open(t.Context(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if again, err := ports.Open(t.Context(), 0); again != first || err != nil {
		t.Errorf("Open(0) = %d, %v after it answered %d", again, err, first)
	}
	if first == second || len(*listeners) != 2 {
		t.Errorf("the ports are %d and %d on %d listeners, want two ports", first, second, len(*listeners))
	}
	for _, listener := range *listeners {
		if addr, isTCP := listener.Addr().(*net.TCPAddr); !isTCP || !addr.IP.IsLoopback() {
			t.Errorf("a port is opened on %s, want the loopback address", listener.Addr())
		}
	}
}

func TestPortsRefuseAnIndexOutOfOrderAndEveryIndexAfterClose(t *testing.T) {
	ports, listeners := openPorts(t)

	for _, index := range []int{-1, 1} {
		if port, err := ports.Open(t.Context(), index); port != 0 || !errors.Is(err, loopback.ErrIndex) {
			t.Errorf("Open(%d) = %d, %v, want 0 and %v", index, port, err, loopback.ErrIndex)
		}
	}
	ports.Close()
	if port, err := ports.Open(t.Context(), 0); port != 0 || !errors.Is(err, loopback.ErrClosed) {
		t.Errorf("Open(0) after Close = %d, %v, want 0 and %v", port, err, loopback.ErrClosed)
	}
	if len(*listeners) != 0 {
		t.Errorf("%d ports opened, want none", len(*listeners))
	}
}

func TestPortsAreNotAcceptingOnceOneOfThemIsClosed(t *testing.T) {
	ports, listeners := openPorts(t)
	for index := range 2 {
		if _, err := ports.Open(t.Context(), index); err != nil {
			t.Fatal(err)
		}
	}
	if !ports.IsAccepting() {
		t.Error("IsAccepting() = false with every port open")
	}

	if err := (*listeners)[1].Close(); err != nil {
		t.Fatal(err)
	}

	if ports.IsAccepting() {
		t.Error("IsAccepting() = true with a closed port")
	}
}
