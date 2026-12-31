package loopback_test

import (
	"errors"
	"net"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
)

func openPage(t *testing.T) *loopback.Ports {
	t.Helper()
	page, err := loopback.Listen(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	closeAtEnd(t, page)
	return loopback.NewPorts(page.Port)
}

func openPort(t *testing.T, ports *loopback.Ports, index int) (int, net.Listener) {
	t.Helper()
	port, opened, err := ports.Open(t.Context(), index)
	if err != nil {
		t.Fatal(err)
	}
	if opened == nil {
		t.Fatalf("Open(%d) opened no port", index)
	}
	closeAtEnd(t, opened)
	return port, opened
}

func closeAtEnd(t *testing.T, listener net.Listener) {
	t.Helper()
	t.Cleanup(func() {
		if err := listener.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	})
}

func TestPortsOpenOnTheLoopbackAddressInOrder(t *testing.T) {
	ports := openPage(t)

	first, firstListener := openPort(t, ports, 0)
	second, secondListener := openPort(t, ports, 1)

	if first == second || first == ports.Page() || second == ports.Page() {
		t.Errorf("the ports are %d and %d beside %d of the page, want three ports", first, second, ports.Page())
	}
	for _, listener := range []net.Listener{firstListener, secondListener} {
		if addr, isTCP := listener.Addr().(*net.TCPAddr); !isTCP || !addr.IP.IsLoopback() {
			t.Errorf("a port is opened on %s, want the loopback address", listener.Addr())
		}
	}
	if port, opened, err := ports.Open(t.Context(), 0); port != first || opened != nil || err != nil {
		t.Errorf("Open(0) = %d, %v, %v with port %d open, want that port and no listener", port, opened, err, first)
	}
}

func TestPortsRefuseAnIndexOutOfOrderAndEveryIndexAfterClose(t *testing.T) {
	ports := openPage(t)

	for _, index := range []int{-1, 1} {
		if port, opened, err := ports.Open(t.Context(), index); port != 0 || opened != nil || !errors.Is(err, loopback.ErrIndex) {
			t.Errorf("Open(%d) = %d, %v, %v, want %v", index, port, opened, err, loopback.ErrIndex)
		}
	}
	ports.Close()
	if port, opened, err := ports.Open(t.Context(), 0); port != 0 || opened != nil || !errors.Is(err, loopback.ErrClosed) {
		t.Errorf("Open(0) after Close = %d, %v, %v, want %v", port, opened, err, loopback.ErrClosed)
	}
}

func TestPortsAreNotAcceptingOnceOneOfThemIsClosed(t *testing.T) {
	ports := openPage(t)
	openPort(t, ports, 0)
	_, last := openPort(t, ports, 1)
	if !ports.IsAccepting() {
		t.Error("IsAccepting() = false with every port open")
	}

	if err := last.Close(); err != nil {
		t.Fatal(err)
	}

	if ports.IsAccepting() {
		t.Error("IsAccepting() = true with a closed port")
	}
}
