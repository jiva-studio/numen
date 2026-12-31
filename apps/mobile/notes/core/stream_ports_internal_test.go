package core

import (
	"errors"
	"net"
	"net/http"
	"testing"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
)

func TestStartRestartsAServerWhoseStreamPortRefusesConnections(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	port := startIn(t, core, dir)
	firstToken := core.Token()
	ports := loopback.NewPorts(port, func(listener net.Listener) {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := ports.Open(t.Context(), 0); err != nil {
		t.Fatal(err)
	}
	core.mu.Lock()
	core.running.ports = ports
	core.mu.Unlock()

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
	ports := core.running.ports
	if err := core.Stop(); err != nil {
		t.Fatal(err)
	}

	port, err := ports.Open(t.Context(), 0)
	if port != 0 || !errors.Is(err, loopback.ErrClosed) {
		t.Errorf("Open() after Stop = %d, %v, want 0 and %v", port, err, loopback.ErrClosed)
	}
	if got := getStreamPortStatus(err); got != http.StatusServiceUnavailable {
		t.Errorf("a stopped core answers %d, want %d", got, http.StatusServiceUnavailable)
	}
}
