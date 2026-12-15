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
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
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

// drainingAtlas is a host running the atlas plugin, which drains its calls on shutdown, with no lease on it.
type drainingAtlas struct {
	t      *testing.T
	plugin *drainingLifecycle
	host   *pluginhost.Host
}

func newDrainingAtlas(t *testing.T) drainingAtlas {
	t.Helper()
	plugin := &drainingLifecycle{asked: make(chan struct{}), answer: make(chan struct{})}
	host := newEventHostWithClock(t, testsupport.NewClock(),
		map[string]catalogmanifest.Manifest{atlasPlugin: {}},
		map[string]int{atlasPlugin: serveDrainingPlugin(t, plugin)},
	)
	startAtlas(t, host.Management)
	host.Management.Activation.Release(atlasPlugin, endpointOf(host.Management, atlasPlugin).Token, getTestHolder())
	return drainingAtlas{t: t, plugin: plugin, host: host}
}

func (a drainingAtlas) getState() lifecycle.ProcessState {
	return supervisorOf(a.host.Management, atlasPlugin).GetState()
}

func (a drainingAtlas) release() {
	a.host.Management.Teardown.ReleaseProcess(a.t.Context(), atlasPlugin)
}

func (a drainingAtlas) tearDown() {
	if err := a.host.Management.Teardown.TeardownAll(context.WithoutCancel(a.t.Context()), releaseGrace); err != nil {
		a.t.Errorf("TeardownAll: %v", err)
	}
}

func TestTheReleaseIsAnsweredBeforeTheReleasedProcessStops(t *testing.T) {
	atlas := newDrainingAtlas(t)

	atlas.release()

	<-atlas.plugin.asked
	if state := atlas.getState(); state != lifecycle.StateDeactivating {
		t.Errorf("state while the plugin drains the call that asked for the release = %v, want deactivating", state)
	}
	close(atlas.plugin.answer)
	wiretest.WaitUntil(t, "the released plugin to stop", func() bool { return atlas.getState() == lifecycle.StateDormant })
}

func TestTheShutdownOfTheHostWaitsForTheStopOfAReleasedProcess(t *testing.T) {
	atlas := newDrainingAtlas(t)
	atlas.release()
	<-atlas.plugin.asked

	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		atlas.tearDown()
	}()
	close(atlas.plugin.answer)
	<-stopped

	if state := atlas.getState(); state != lifecycle.StateDormant {
		t.Errorf("state after the shutdown of the host = %v, want dormant", state)
	}
}
