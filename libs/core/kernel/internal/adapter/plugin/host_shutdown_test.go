package plugin_test

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/eventbus"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

func TestAShutDownHostDoesNotStartPluginsAgain(t *testing.T) {
	host := newDiscoveredHost(t)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))

	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}

	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); !errors.Is(err, plugin.ErrHostClosed) {
		t.Fatalf("expected plugin.ErrHostClosed, got %v", err)
	}
	if started.Load() != 0 {
		t.Fatalf("a plugin was launched after shutdown")
	}
}

func TestClosingTheEventBusWaitsForDispatchesInFlight(t *testing.T) {
	clk := testsupport.NewClock()
	bus := eventbus.New(nil, clk, time.Millisecond, 10*time.Millisecond, nil)
	entered := make(chan struct{})
	release := make(chan struct{})
	bus.Subscribe("onSlow", func(_ context.Context, _ string) error {
		close(entered)
		<-release
		return nil
	})

	bus.Publish("onSlow")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(time.Millisecond)
	}()
	<-entered

	closed := make(chan error, 1)
	go func() { closed <- bus.Close(t.Context()) }()

	select {
	case err := <-closed:
		t.Fatalf("Close returned while a dispatch was in flight: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	<-advanced
}

// startedChild is a child process a plugin started: its pid and the port it listens on.
type startedChild struct {
	pid  int
	port int
}

func readStartedChild(t *testing.T, file string) startedChild {
	t.Helper()
	var child startedChild
	wiretest.WaitUntil(t, "the plugin to start its child process", func() bool {
		data, err := os.ReadFile(file)
		if err != nil {
			return false
		}
		pid, port, _ := strings.Cut(string(data), " ")
		var pidErr, portErr error
		child.pid, pidErr = strconv.Atoi(pid)
		child.port, portErr = strconv.Atoi(port)
		return pidErr == nil && portErr == nil
	})
	t.Cleanup(func() {
		if proc, err := os.FindProcess(child.pid); err == nil {
			wiretest.KillProcess(t, proc)
			waitForExit(t, proc)
		}
	})
	return child
}

func isListening(ctx context.Context, port int) bool {
	dialer := net.Dialer{Timeout: 200 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	return conn.Close() == nil
}

func TestStopKillsTheChildrenOfAPlugin(t *testing.T) {
	host, binary := newHostOfAPluginWritingToStderr(t)
	childFile := filepath.Join(t.TempDir(), "child")
	writeHook(t, binary, childFileHook, childFile)
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive: %v", err)
	}
	child := readStartedChild(t, childFile)
	if !isListening(t.Context(), child.port) {
		t.Fatalf("the child process %d of the plugin does not listen on %d", child.pid, child.port)
	}

	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}

	wiretest.WaitUntil(t, "the child process of the stopped plugin to end", func() bool { return !isListening(t.Context(), child.port) })
}
