package plugin_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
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
	atlas := newDormantDrainingAtlas(t)
	startAtlas(t, atlas.host.Management)
	atlas.host.Management.Activation.Release(atlasPlugin, endpointOf(atlas.host.Management, atlasPlugin).Token, getTestHolder())
	return atlas
}

func newDormantDrainingAtlas(t *testing.T) drainingAtlas {
	t.Helper()
	plugin := &drainingLifecycle{asked: make(chan struct{}), answer: make(chan struct{})}
	host := newEventHostWithClock(t, testsupport.NewClock(),
		map[string]catalogmanifest.Manifest{atlasPlugin: {}},
		map[string]int{atlasPlugin: serveDrainingPlugin(t, plugin)},
	)
	return drainingAtlas{t: t, plugin: plugin, host: host}
}

func (a drainingAtlas) newReleaseClient(token string) numenv1connect.HostProcessServiceClient {
	a.t.Helper()
	lender := hostendpoint.NewLender()
	lender.Update(func(l *hostendpoint.Lent) { l.Work = run.NewPluginWork(&run.Lock{}, run.NewTasks(), nil) })
	callers := hostendpoint.Callers{
		Activation: a.host.Management.Activation,
		Lent:       hostendpoint.NewServices(lender.Get),
		Processes:  hostendpoint.ProcessUseCases{Release: a.host.Management.Teardown},
	}
	a.host.Supervision.Endpoint.Replace(hostendpoint.NewServer(hostendpoint.Address, callers, hostendpoint.AccountCalls{}))
	port, err := a.host.Supervision.Services.OpenHostEndpoint(a.t.Context())
	if err != nil || port == 0 {
		a.t.Fatalf("the host endpoint is not serving: port %d, %v", port, err)
	}
	return numenv1connect.NewHostProcessServiceClient(
		http.DefaultClient, "http://127.0.0.1:"+strconv.Itoa(port), connect.WithInterceptors(transport.CreateAuthInterceptor(token)))
}

func (a drainingAtlas) askRelease(client numenv1connect.HostProcessServiceClient) error {
	_, err := client.ReleaseProcess(a.t.Context(), connect.NewRequest(&v1.ReleaseProcessRequest{}))
	return err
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

// The plugin asks for its release after it answered the question it was started for, and the host stops a process
// that only answered a question as soon as the answer comes: the release reaches a process the host stops.
func TestTheReleaseAskedAfterTheAnswerToAQuestionIsAnswered(t *testing.T) {
	atlas := newDormantDrainingAtlas(t)
	endpoint, err := atlas.host.Management.Activation.EnsureActiveForQuestion(t.Context(), atlasPlugin, getTestHolder())
	if err != nil {
		t.Fatal(err)
	}
	client := atlas.newReleaseClient(endpoint.Token)
	atlas.host.Management.Activation.ReleaseQuestion(atlasPlugin, endpoint.Token, getTestHolder())
	<-atlas.plugin.asked

	err = atlas.askRelease(client)

	close(atlas.plugin.answer)
	if err != nil {
		t.Errorf("release asked while the host stops the process = %v, want it answered", err)
	}
	wiretest.WaitUntil(t, "the plugin to stop", func() bool { return atlas.getState() == lifecycle.StateDormant })
}

func TestASecondReleaseOfTheProcessIsAnswered(t *testing.T) {
	atlas := newDrainingAtlas(t)
	client := atlas.newReleaseClient(endpointOf(atlas.host.Management, atlasPlugin).Token)
	if err := atlas.askRelease(client); err != nil {
		t.Fatal(err)
	}
	<-atlas.plugin.asked

	err := atlas.askRelease(client)

	close(atlas.plugin.answer)
	if err != nil {
		t.Errorf("second release = %v, want it answered", err)
	}
	wiretest.WaitUntil(t, "the plugin to stop", func() bool { return atlas.getState() == lifecycle.StateDormant })
}

func TestTheTokenOfAStoppedProcessReleasesNothing(t *testing.T) {
	atlas := newDrainingAtlas(t)
	client := atlas.newReleaseClient(endpointOf(atlas.host.Management, atlasPlugin).Token)
	close(atlas.plugin.answer)
	if err := atlas.host.Management.Teardown.StopPlugin(t.Context(), atlasPlugin); err != nil {
		t.Fatal(err)
	}

	err := atlas.askRelease(client)

	if connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Errorf("release with the token of a stopped process = %v, want it unauthenticated", err)
	}
}
