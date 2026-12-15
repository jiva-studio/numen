package plugin_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// drainingLifecycle is a plugin that asked for its release from inside a call it serves: its shutdown drains
// that call, so it ends only once the call has its answer, which the test gives with answer.
type drainingLifecycle struct {
	wiretest.PluginLifecycle
	asked  chan struct{}
	answer chan struct{}
}

func (l *drainingLifecycle) Shutdown(
	ctx context.Context, _ *connect.Request[v1.ShutdownRequest],
) (*connect.Response[v1.ShutdownResponse], error) {
	close(l.asked)
	select {
	case <-l.answer:
	case <-ctx.Done():
		return nil, connect.NewError(connect.CodeDeadlineExceeded, ctx.Err())
	}
	return connect.NewResponse(&v1.ShutdownResponse{}), nil
}

func serveDrainingPlugin(t *testing.T, plugin *drainingLifecycle) int {
	t.Helper()
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(plugin))
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("expected *net.TCPAddr, got %T", srv.Listener.Addr())
	}
	return addr.Port
}

func newDrainingAtlas(t *testing.T) (*drainingLifecycle, func() lifecycle.ProcessState, func(), func()) {
	t.Helper()
	plugin := &drainingLifecycle{asked: make(chan struct{}), answer: make(chan struct{})}
	host := newEventHostWithClock(t, testsupport.NewClock(),
		map[string]catalogmanifest.Manifest{atlasPlugin: {}},
		map[string]int{atlasPlugin: serveDrainingPlugin(t, plugin)},
	)
	startAtlas(t, host.Management)
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())
	getState := func() lifecycle.ProcessState { return supervisorOf(host.Management, atlasPlugin).GetState() }
	release := func() { host.Management.Teardown.ReleaseProcess(t.Context(), atlasPlugin) }
	tearDown := func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), releaseGrace); err != nil {
			t.Errorf("TeardownAll: %v", err)
		}
	}
	return plugin, getState, release, tearDown
}

func TestTheReleaseIsAnsweredBeforeTheReleasedProcessStops(t *testing.T) {
	plugin, getState, release, _ := newDrainingAtlas(t)

	release()

	<-plugin.asked
	if state := getState(); state != lifecycle.StateDeactivating {
		t.Errorf("state while the plugin drains the call that asked for the release = %v, want deactivating", state)
	}
	close(plugin.answer)
	wiretest.WaitUntil(t, "the released plugin to stop", func() bool { return getState() == lifecycle.StateDormant })
}

func TestTheShutdownOfTheHostWaitsForTheStopOfAReleasedProcess(t *testing.T) {
	plugin, getState, release, tearDown := newDrainingAtlas(t)
	release()
	<-plugin.asked

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		tearDown()
	}()
	close(plugin.answer)
	<-stopped

	if state := getState(); state != lifecycle.StateDormant {
		t.Errorf("state after the shutdown of the host = %v, want dormant", state)
	}
}
