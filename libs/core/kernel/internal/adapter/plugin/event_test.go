package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/shared/protocol"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	catalogmanifest "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifestjson"
)

// eventRecorder serves numen.v1.PluginEventService and records every event it receives.
type eventRecorder struct {
	numenv1connect.UnimplementedPluginEventServiceHandler
	mu      sync.Mutex
	events  []string
	reason  string
	failure error
}

func (r *eventRecorder) DeliverEvent(
	_ context.Context,
	req *connect.Request[v1.DeliverEventRequest],
) (*connect.Response[v1.DeliverEventResponse], error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, req.Msg.GetEvent())
	if r.failure != nil {
		return nil, r.failure
	}
	if r.reason != "" {
		return connect.NewResponse(&v1.DeliverEventResponse{
			Error:  v1.ErrorCode_ERROR_CODE_INTERNAL,
			Detail: r.reason,
		}), nil
	}
	return connect.NewResponse(&v1.DeliverEventResponse{}), nil
}

func (r *eventRecorder) getEvents() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.events)
}

func servePlugin(t *testing.T, recorder *eventRecorder) int {
	t.Helper()
	mux := http.NewServeMux()
	wiretest.HandlePluginLifecycle(mux)
	if recorder != nil {
		mux.Handle(numenv1connect.NewPluginEventServiceHandler(recorder))
	}
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	addr, ok := srv.Listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("expected *net.TCPAddr, got %T", srv.Listener.Addr())
	}
	return addr.Port
}

func newEventHost(t *testing.T, manifests map[string]catalogmanifest.Manifest, ports map[string]int) *pluginhost.Host {
	t.Helper()
	return newEventHostWithClock(t, testsupport.GetMachine(), manifests, ports)
}

func newEventHostWithClock(t *testing.T, clock container.PluginClock, manifests map[string]catalogmanifest.Manifest, ports map[string]int) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(t, clock, "desktop.notes")
	host.Management.ContentTypes.SetContentTypeTable(contenttype.Open())
	for id, manifest := range manifests {
		manifest.ID = id
		manifest.Backend.Entrypoint = "bin/plugin"
		setPlugin(host.Management, id, catalogmanifest.DiscoveredPlugin{Manifest: manifest})
	}
	var mu sync.Mutex
	var procs []*os.Process
	t.Cleanup(func() {
		mu.Lock()
		defer mu.Unlock()
		for _, proc := range procs {
			wiretest.KillProcess(t, proc)
		}
	})
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, p catalogmanifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		cmd := wiretest.NewIdleCommand(context.WithoutCancel(ctx))
		if err := cmd.Start(); err != nil {
			return nil, nil, err
		}
		mu.Lock()
		procs = append(procs, cmd.Process)
		mu.Unlock()
		handshake := fmt.Sprintf("NUMEN_READY port=%d\n", ports[p.Manifest.ID])
		return cmd.Process, io.NopCloser(strings.NewReader(handshake)), nil
	})
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), 50*time.Millisecond); err != nil {
			t.Errorf("TeardownAll failed: %v", err)
		}
	})
	return host
}

// indexChangedEvent is the event the host emits when indexing changed the index of a vault.
const indexChangedEvent = catalogmanifest.ActivationEventIndexChanged + ":vault-1"

func TestTriggerEventStartsOnlyPluginsDeclaringTheEvent(t *testing.T) {
	vectors, onDemand := &eventRecorder{}, &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{
			"md.test.vectors":  {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}},
			"md.test.ondemand": {},
		},
		map[string]int{
			"md.test.vectors":  servePlugin(t, vectors),
			"md.test.ondemand": servePlugin(t, onDemand),
		},
	)

	activated, err := host.Management.Events.TriggerEvent(t.Context(), "onCommand:run")
	if err != nil {
		t.Fatalf("TriggerEvent failed: %v", err)
	}
	if len(activated) != 0 {
		t.Fatalf("activated %v on undeclared event, want none", activated)
	}

	activated, err = host.Management.Events.TriggerEvent(t.Context(), protocol.GetIndexChangedEvent("vault-1"))
	if err != nil {
		t.Fatalf("TriggerEvent failed: %v", err)
	}
	if !slices.Equal(activated, []string{"md.test.vectors"}) {
		t.Fatalf("activated %v on search source ready, want [md.test.vectors]", activated)
	}

	if got := onDemand.getEvents(); len(got) != 0 {
		t.Fatalf("on-demand plugin received %v, want nothing", got)
	}
}

func TestToolsSearchRelevanceRunsOnFilesChangedAndEvictsWhenIdle(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "..", "..", "plugins", "tools-search-relevance", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := manifestjson.Read(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	clock := testsupport.NewClock()
	recorder := &eventRecorder{}
	host := newEventHostWithClock(t, clock,
		map[string]catalogmanifest.Manifest{parsed.ID: parsed},
		map[string]int{parsed.ID: servePlugin(t, recorder)},
	)

	for _, event := range []string{"onCommand:run", indexChangedEvent, catalogmanifest.ActivationEventFilesChanged + ":"} {
		activated, triggerErr := host.Management.Events.TriggerEvent(t.Context(), event)
		if triggerErr != nil {
			t.Fatalf("TriggerEvent(%q) failed: %v", event, triggerErr)
		}
		if len(activated) != 0 {
			t.Fatalf("TriggerEvent(%q) activated %v, want none", event, activated)
		}
	}
	if status, ok := host.Management.Registry.GetPluginStatus(parsed.ID); !ok || status.IsActive {
		t.Fatalf("status after the undeclared events = %+v (ok=%v), want inactive", status, ok)
	}

	filesChangedEvent := protocol.GetFilesChangedEvent("vault-1")
	activated, err := host.Management.Events.TriggerEvent(t.Context(), filesChangedEvent)
	if err != nil {
		t.Fatalf("TriggerEvent(%q) failed: %v", filesChangedEvent, err)
	}
	if !slices.Equal(activated, []string{parsed.ID}) {
		t.Fatalf("activated %v, want [%s]", activated, parsed.ID)
	}
	if status, ok := host.Management.Registry.GetPluginStatus(parsed.ID); !ok || !status.IsActive {
		t.Fatalf("status after a file change = %+v (ok=%v), want active", status, ok)
	}
	if got := recorder.getEvents(); !slices.Equal(got, []string{filesChangedEvent}) {
		t.Fatalf("received events %v, want [%s]", got, filesChangedEvent)
	}

	clock.Advance(supervision.IdleThreshold + time.Second)
	evicted := host.Management.Teardown.EvictIdle(t.Context(), supervision.IdleThreshold, 50*time.Millisecond)
	if !slices.Equal(evicted, []string{parsed.ID}) {
		t.Fatalf("evicted %v, want [%s]", evicted, parsed.ID)
	}
	if status, ok := host.Management.Registry.GetPluginStatus(parsed.ID); !ok || status.IsActive {
		t.Fatalf("status after idle eviction = %+v (ok=%v), want inactive", status, ok)
	}
}

func TestAnEventPublishedOnTheBusReachesTheSubscribedPlugin(t *testing.T) {
	vectors := &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.vectors": {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}}},
		map[string]int{"md.test.vectors": servePlugin(t, vectors)},
	)

	host.Management.Events.EmitEvent(indexChangedEvent)
	if err := host.Management.Events.GetEventBus().Flush(t.Context()); err != nil {
		t.Fatalf("Flush failed: %v", err)
	}

	if got := vectors.getEvents(); !slices.Equal(got, []string{indexChangedEvent}) {
		t.Fatalf("the plugin received %v, want [%s]", got, indexChangedEvent)
	}
}

func TestAPluginThatConsumesNoEventsIsActivatedWithoutAnError(t *testing.T) {
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.silent": {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}}},
		map[string]int{"md.test.silent": servePlugin(t, nil)},
	)

	activated, err := host.Management.Events.TriggerEvent(t.Context(), indexChangedEvent)
	if err != nil {
		t.Fatalf("TriggerEvent() = %v, want no error for a plugin that takes no events", err)
	}
	if !slices.Equal(activated, []string{"md.test.silent"}) {
		t.Fatalf("activated %v, want [md.test.silent]", activated)
	}
}

func TestTriggerEvent_PluginErrorDoesNotBlockOtherPlugins(t *testing.T) {
	refusing := &eventRecorder{reason: "the index is closed"}
	working := &eventRecorder{}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{
			"a.refusing": {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}},
			"b.working":  {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}},
		},
		map[string]int{"a.refusing": servePlugin(t, refusing), "b.working": servePlugin(t, working)},
	)

	_, err := host.Management.Events.TriggerEvent(t.Context(), indexChangedEvent)

	if !errors.Is(err, transport.ErrEventRefused) || !strings.Contains(err.Error(), "deliver "+indexChangedEvent+" to plugin a.refusing") || !strings.Contains(err.Error(), "the index is closed") {
		t.Fatalf("TriggerEvent() = %v, want the rejection naming the event and the plugin", err)
	}
	if got := working.getEvents(); !slices.Equal(got, []string{indexChangedEvent}) {
		t.Fatalf("the working plugin received %v, want [%s]", got, indexChangedEvent)
	}
}

func TestAPluginWhoseEventCallFailsIsReportedApartFromAError(t *testing.T) {
	failing := &eventRecorder{failure: connect.NewError(connect.CodeInternal, errors.New("the handler panicked"))}
	host := newEventHost(t,
		map[string]catalogmanifest.Manifest{"md.test.failing": {ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}}},
		map[string]int{"md.test.failing": servePlugin(t, failing)},
	)

	_, err := host.Management.Events.TriggerEvent(t.Context(), indexChangedEvent)

	if err == nil || errors.Is(err, transport.ErrEventRefused) || connect.CodeOf(err) != connect.CodeInternal {
		t.Fatalf("TriggerEvent() = %v, want the failed call reported as %v and not as an error", err, connect.CodeInternal)
	}
}

func TestReadEventErrorHandlesEveryCode(t *testing.T) {
	if err := transport.ConvertEventRefusal(v1.ErrorCode_ERROR_CODE_UNSPECIFIED, "the index is closed"); err != nil {
		t.Fatalf("ConvertEventRefusal(UNSPECIFIED) = %v, want nil", err)
	}
	err := transport.ConvertEventRefusal(v1.ErrorCode_ERROR_CODE_INTERNAL, "the index is closed")
	if !errors.Is(err, transport.ErrEventRefused) || !strings.Contains(err.Error(), "the index is closed") || strings.Contains(err.Error(), "unknown code") {
		t.Fatalf("ConvertEventRefusal(INTERNAL) = %v, want event refusal with detail", err)
	}
	if err := transport.ConvertEventRefusal(v1.ErrorCode(99), "why"); !errors.Is(err, transport.ErrEventRefused) || !strings.Contains(err.Error(), "unknown code 99") {
		t.Fatalf("convertEventRefusal(99) = %v, want an error naming the unknown code", err)
	}
}

// A delivery of an emitted event that fails after EmitEvent returned reaches the handler the host reports
// its problems to.
func TestAFailedDeliveryOfAnEventIsReported(t *testing.T) {
	host := newEventHost(t, nil, nil)
	failure := errors.New("the listener refused the event")
	reported := make(chan struct{})
	var once sync.Once
	host.Supervision.Failures.SetErrorHandler(func(err error) {
		if errors.Is(err, failure) {
			once.Do(func() { close(reported) })
		}
	})
	unsubscribe := host.Management.Events.GetEventBus().Subscribe("onRefused", func(context.Context, string) error { return failure })
	defer unsubscribe()

	host.Management.Events.EmitEvent("onRefused")

	select {
	case <-reported:
	case <-time.After(5 * time.Second):
		t.Fatal("the failed delivery was not reported")
	}
}

func TestTriggerEventContinuesPastAFailingPlugin(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	for _, id := range []string{"a.failing", "b.working"} {
		setPlugin(host.Management, id, catalogmanifest.DiscoveredPlugin{Manifest: catalogmanifest.Manifest{
			ID: id, ActivationEvents: []catalogmanifest.ActivationEvent{{Event: catalogmanifest.ActivationEventIndexChanged}}, Backend: catalogmanifest.Backend{Entrypoint: "bin/plugin"},
		}})
	}
	var started atomic.Int32
	working := startSleepLauncher(t, &started, nil)
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, p catalogmanifest.DiscoveredPlugin, portNumber int, token string) (*os.Process, io.ReadCloser, error) {
		if p.Manifest.ID == "a.failing" {
			return nil, nil, errors.New("exec format error")
		}
		return working(ctx, p, portNumber, token)
	})

	activated, err := host.Management.Events.TriggerEvent(t.Context(), catalogmanifest.ActivationEventIndexChanged)

	if err == nil {
		t.Fatal("expected the failing plugin to be reported")
	}
	if len(activated) != 1 || activated[0] != "b.working" {
		t.Fatalf("expected the working plugin to be activated, got %v", activated)
	}
	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}
