package core

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
	"unsafe"

	"github.com/jiva-studio/numen/apps/mobile/notes/internal/loopback"
	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
)

func getListenersOf(t *testing.T, server *http.Server) []net.Listener {
	t.Helper()
	elem := reflect.ValueOf(server).Elem()
	lockField := elem.FieldByName("mu")
	lock, isMutex := reflect.TypeAssert[*sync.Mutex](reflect.NewAt(lockField.Type(), unsafe.Pointer(lockField.UnsafeAddr())))
	if !isMutex {
		t.Fatal("the lock of the server is not a sync.Mutex")
	}
	setField := elem.FieldByName("listeners")
	target := reflect.NewAt(setField.Type(), unsafe.Pointer(setField.UnsafeAddr())).Elem()
	lock.Lock()
	defer lock.Unlock()
	var found []net.Listener
	for _, key := range target.MapKeys() {
		found = append(found, *(*net.Listener)(key.UnsafePointer()))
	}
	return found
}

func closeListenersOf(t *testing.T, server *http.Server) {
	t.Helper()
	var found []net.Listener
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for len(found) == 0 && ctx.Err() == nil {
		found = getListenersOf(t, server)
		if len(found) > 0 {
			break
		}
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if len(found) == 0 {
		t.Fatal("the server is accepting on no listener")
	}
	for _, one := range found {
		if err := one.Close(); err != nil {
			t.Fatalf("closing the listener: %v", err)
		}
	}
}

func TestPortIsZeroOnceTheServerEndedOnItsOwn(t *testing.T) {
	core := NewCore()
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	core.running.isDown.Store(true)
	core.mu.Unlock()
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d for a server that ended", got)
	}
}

func TestPort_ZeroAndErrorLoggedAfterServerStopsAccepting(t *testing.T) {
	core := NewCore()
	read := captureStderr(t)
	startIn(t, core, t.TempDir())
	core.mu.Lock()
	server := core.running.server
	core.mu.Unlock()
	closeListenersOf(t, server)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for core.Port() != 0 && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if got := core.Port(); got != 0 {
		t.Errorf("Port() = %d for a server that stopped accepting", got)
	}
	if err := core.Stop(); err != nil {
		t.Logf("Stop() = %v", err)
	}
	if response := read(); !strings.Contains(response, "numen: accept") {
		t.Errorf("nothing said the server stopped accepting: %q", response)
	}
}

func TestStartRestartsAServerThatStopped(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	firstToken := core.Token()

	core.mu.Lock()
	server := core.running.server
	cancel := core.running.stop
	wasCanceled := false
	core.running.stop = func() {
		wasCanceled = true
		cancel()
	}
	core.mu.Unlock()
	closeListenersOf(t, server)

	ctx, cancelWait := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancelWait()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for core.Port() != 0 && ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case <-ticker.C:
		}
	}
	if got := core.Port(); got != 0 {
		t.Fatalf("Port() = %d for a server that stopped accepting", got)
	}

	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("Start() after server stopped: %v", err)
	}
	if !wasCanceled {
		t.Error("restarting did not cancel the previous server context")
	}
	if port == 0 || core.Port() != port {
		t.Fatalf("Start() = %d with Port() = %d, want a listening port", port, core.Port())
	}
	if token := core.Token(); token == "" || token == firstToken {
		t.Fatalf("Token() = %q, want a new non-empty token", token)
	}

	url := fmt.Sprintf("http://127.0.0.1:%d/numen.v1.FileService/ListFiles", port)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, url, strings.NewReader(`{"folder":""}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+core.Token())
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Connect-Protocol-Version", "1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request to restarted server failed: %v", err)
	}
	if err := res.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK {
		t.Errorf("restarted server answered %s, want 200 OK", res.Status)
	}
}

func TestStartRestartsAServerWhosePortRefusesConnections(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	firstToken := core.Token()

	// The serve has not noticed yet that the phone took its socket: the core still names a port, and nothing takes a
	// connection there.
	var listenConfig net.ListenConfig
	freed, err := listenConfig.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr, ok := freed.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("listening on %s, which is no TCP address", freed.Addr())
	}
	deadPort := addr.Port
	if err := freed.Close(); err != nil {
		t.Fatal(err)
	}
	core.mu.Lock()
	core.running.ports = loopback.NewPorts(deadPort, func(net.Listener) {})
	core.mu.Unlock()

	port, err := core.Start(dir)
	if err != nil {
		t.Fatalf("Start() with a port that takes no connection: %v", err)
	}
	if port == deadPort {
		t.Fatalf("Start() = %d, the port that takes no connection", port)
	}
	if token := core.Token(); token == firstToken {
		t.Errorf("Token() = %q, want the token of the new server", token)
	}
	if !loopback.IsAccepting(port) {
		t.Errorf("port %d of the new server takes no connection", port)
	}
}

func TestStartAnswersTheErrorOfClosingAServerThatEnded(t *testing.T) {
	core := NewCore()
	dir := t.TempDir()
	startIn(t, core, dir)
	closeErr := errors.New("the window will not close")

	core.mu.Lock()
	live := core.running.opened
	core.running.opened = editor.NewInstallation(nil, editor.Lifecycle{Close: refusingCloser{closeErr}}, nil, nil)
	core.running.isDown.Store(true)
	core.mu.Unlock()
	t.Cleanup(func() {
		if err := live.Close(); err != nil {
			t.Error(err)
		}
	})

	if port, err := core.Start(dir); !errors.Is(err, closeErr) || port != 0 {
		t.Errorf("Start() = %d, %v, want 0 and the error of closing the window", port, err)
	}
	if got := core.Port(); got != 0 {
		t.Errorf("a start that failed listens on %d", got)
	}
}
