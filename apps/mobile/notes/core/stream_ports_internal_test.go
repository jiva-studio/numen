package core

import (
	"errors"
	"net"
	"net/http"
	"testing"
)

func TestEveryPortOfTheCoreIsOnTheLoopbackAddress(t *testing.T) {
	core := NewCore()
	port := startIn(t, core, t.TempDir())
	streamPort, err := core.running.streamPorts.open(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !isAccepting(port) || !isAccepting(streamPort) {
		t.Fatalf("the ports %d and %d do not both take a connection", port, streamPort)
	}

	for _, listener := range getListenersOf(t, core.running.server) {
		addr, isTCP := listener.Addr().(*net.TCPAddr)
		if !isTCP || !addr.IP.IsLoopback() {
			t.Errorf("the core listens on %s, want the loopback address", listener.Addr())
		}
	}
}

func TestStartRestartsAServerWhoseStreamPortRefusesConnections(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	firstToken := core.Token()
	closed, err := listenLocal(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	ports := core.running.streamPorts
	ports.mu.Lock()
	ports.ports = []int{closed.port}
	ports.mu.Unlock()

	if _, err := core.Start(dir); err != nil {
		t.Fatalf("Start() with a stream port that takes no connection: %v", err)
	}

	if core.Token() == firstToken {
		t.Error("the core kept a server whose stream port takes no connection")
	}
}

func TestAStoppedCoreOpensNoStreamPort(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	ports := core.running.streamPorts
	if err := core.Stop(); err != nil {
		t.Fatal(err)
	}

	port, err := ports.open(t.Context(), 0)
	if port != 0 || !errors.Is(err, http.ErrServerClosed) {
		t.Errorf("open() after Stop = %d, %v, want 0 and %v", port, err, http.ErrServerClosed)
	}
	if got := getStreamPortStatus(err); got != http.StatusServiceUnavailable {
		t.Errorf("a stopped core answers %d, want %d", got, http.StatusServiceUnavailable)
	}
}
