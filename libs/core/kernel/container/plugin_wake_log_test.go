package container_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/contenttype"
	domainlogs "github.com/jiva-studio/numen/libs/core/kernel/domain/logs"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/filesystem/vaultconfig"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/indexfile"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/windowsession"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/protocol"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// outlinePluginID is a plugin that follows the markdown files of a vault.
const outlinePluginID = "md.test.outline"

// outlinePlugin records the events it is delivered.
type outlinePlugin struct {
	numenv1connect.UnimplementedPluginEventServiceHandler
	mu     sync.Mutex
	events []string
}

func (p *outlinePlugin) DeliverEvent(
	_ context.Context, req *connect.Request[v1.DeliverEventRequest],
) (*connect.Response[v1.DeliverEventResponse], error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, req.Msg.GetEvent())
	return connect.NewResponse(&v1.DeliverEventResponse{}), nil
}

func (p *outlinePlugin) getEvents() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.events)
}

// applicationLog is the log the plugin host writes its entries to.
type applicationLog struct {
	mu      sync.Mutex
	entries []domainlogs.Entry
}

func (l *applicationLog) record(entry domainlogs.Entry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = append(l.entries, entry)
}

func (l *applicationLog) listEntries(message string) []domainlogs.Entry {
	l.mu.Lock()
	defer l.mu.Unlock()
	var found []domainlogs.Entry
	for _, entry := range l.entries {
		if entry.Message == message && entry.Properties["plugin"] == strconv.Quote(outlinePluginID) {
			found = append(found, entry)
		}
	}
	return found
}

func serveOutlinePlugin(t *testing.T, plugin numenv1connect.PluginEventServiceHandler) (pluginDir string, port int) {
	t.Helper()
	mux := http.NewServeMux()
	wiretest.HandlePluginLifecycle(mux)
	mux.Handle(numenv1connect.NewPluginEventServiceHandler(plugin))
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	pluginDir = t.TempDir()
	dir := filepath.Join(pluginDir, "outline")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	text := `{"id": "` + outlinePluginID + `", "name": "Outline", "version": "1.0.0", "targets": ["desktop.notes"], "permissions": ["vault:read"],
		"activationEvents": [{"event": "onFilesChanged:text/markdown"}], "backend": {"entrypoint": "bin/outline"}}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return pluginDir, wiretest.GetPort(t, server)
}

func openOutlineHost(t *testing.T, pluginDir string, port int, log *applicationLog, onLaunch func(token string)) *pluginhost.Host {
	t.Helper()
	roles := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", pluginDir)
	roles.Management.ContentTypes.SetContentTypeTable(contenttype.Open())
	if err := roles.Management.Discovery.Discover(); err != nil {
		t.Fatal(err)
	}
	roles.Supervision.Processes.Output.Set(log.record)
	process := wiretest.StartSleepProcess(t)
	launches := &atomic.Int32{}
	roles.Supervision.Processes.SetLauncher(func(_ context.Context, _ manifest.DiscoveredPlugin, _ int, token string) (*os.Process, io.ReadCloser, error) {
		if launches.Add(1) > 1 {
			return nil, nil, errors.New("the outline plugin was started a second time")
		}
		onLaunch(token)
		return process.Process, wiretest.GetReadyOutput(port), nil
	})
	t.Cleanup(func() {
		if err := roles.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	return roles
}

func writeNineNotes(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if _, err := vaultconfig.Initialize(root, vaultconfig.DefaultServiceDir, testsupport.GetEpoch()); err != nil {
		t.Fatal(err)
	}
	trees := []string{"apple", "pear", "plum", "cherry", "quince", "apricot", "peach", "fig", "walnut"}
	for _, tree := range trees {
		text := fmt.Sprintf("# %s\n\nThe %s trees of the orchard bloom in the spring.\n", tree, tree)
		if err := os.WriteFile(filepath.Join(root, tree+".md"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func waitForNoTasks(t *testing.T, installation *editor.Installation) {
	t.Helper()
	server := httptest.NewServer(installation.NewHandler(http.NotFoundHandler(), numenv1connect.WindowServiceName))
	defer server.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	client := numenv1connect.NewWindowServiceClient(server.Client(), server.URL)
	tasks, err := client.WatchTasks(ctx, connect.NewRequest(&v1.WatchTasksRequest{WindowId: "editor"}))
	if err != nil {
		t.Fatal(err)
	}
	defer testsupport.Close(t, tasks)
	for tasks.Receive() {
		if len(tasks.Msg().GetTasks()) == 0 {
			return
		}
	}
	t.Fatalf("task stream ended before the work finished: %v", tasks.Err())
}

// The first indexing of a vault of nine markdown notes wakes the plugin that follows markdown files once, with
// one event, and the log tells that start and that delivery.
func TestTheFirstIndexingOfNineNotesDeliversOneEventToAPluginThatFollowsMarkdown(t *testing.T) {
	t.Parallel()
	outline := &outlinePlugin{}
	pluginDir, port := serveOutlinePlugin(t, outline)
	log := &applicationLog{}
	roles := openOutlineHost(t, pluginDir, port, log, func(string) {})
	root := writeNineNotes(t)

	cfg := container.NewTestInstallation(container.Config{
		Paths: container.Paths{
			IndexPath:    indexfile.GetPath(t),
			RegistryPath: filepath.Join(t.TempDir(), "vaults.json"),
		},
	}, container.AdaptTestPlugins(roles.Management, roles.Supervision))
	ensure, err := cfg.OpenEnsureRegistered(cfg.Resources)
	if err != nil {
		t.Fatal(err)
	}
	v, err := ensure.Execute(root, "orchard", false)
	if err != nil {
		t.Fatal(err)
	}
	installation, err := cfg.OpenWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, t.Context(), container.WindowRequest{Vault: getVaultToShow(t, cfg.Config), Out: io.Discard})
	if err != nil {
		t.Fatal(err)
	}
	testsupport.CloseAfter(t, installation)

	waitForNoTasks(t, installation)
	wiretest.WaitUntil(t, "the outline plugin to be delivered an event", func() bool { return len(outline.getEvents()) > 0 })
	// An event that follows the first comes after one more quiet period of the feed at the earliest, so the
	// test watches two quiet periods before it counts the events.
	select {
	case <-t.Context().Done():
	case <-time.After(2 * windowsession.FeedQuietPeriod):
	}
	if err := roles.Management.Events.GetEventBus().Flush(t.Context()); err != nil {
		t.Fatal(err)
	}

	event := protocol.GetFilesChangedEvent(string(v.ID))
	if got := outline.getEvents(); !slices.Equal(got, []string{event}) {
		t.Fatalf("the outline plugin was delivered %v, want the one event %s", got, event)
	}
	starts := log.listEntries("Plugin started")
	wantStart := map[string]string{"plugin": strconv.Quote(outlinePluginID), "requester": strconv.Quote("Events"), "reason": strconv.Quote("files changed")}
	if len(starts) != 1 || !maps.Equal(withoutDuration(starts[0].Properties), wantStart) {
		t.Errorf("the start entries of the outline plugin are %+v, want one with %v", starts, wantStart)
	}
	deliveries := log.listEntries("Plugin event delivered")
	wantDelivery := map[string]string{"plugin": strconv.Quote(outlinePluginID), "event": strconv.Quote(event), "vault": strconv.Quote(string(v.ID))}
	if len(deliveries) != 1 || !maps.Equal(deliveries[0].Properties, wantDelivery) {
		t.Errorf("the delivery entries of the outline plugin are %+v, want one with %v", deliveries, wantDelivery)
	}
}

func withoutDuration(properties map[string]string) map[string]string {
	others := maps.Clone(properties)
	delete(others, "durationMs")
	return others
}
