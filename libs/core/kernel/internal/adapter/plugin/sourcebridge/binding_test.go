package sourcebridge_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	// remoteSourceID sorts before onDeviceSourceID, as a second source installed later would.
	remoteSourceID   = "md.numen.connections.compute"
	onDeviceSourceID = "md.numen.engines.embeddings"
)

// twoSources is a host with two installed search sources, each answered by its own server.
type twoSources struct {
	roles   pluginhost.Roles
	servers map[string]*mockSourceServer
}

func startTwoSources(t *testing.T) twoSources {
	t.Helper()
	root := t.TempDir()
	servers := map[string]*mockSourceServer{}
	ports := map[string]int{}
	for _, id := range []string{remoteSourceID, onDeviceSourceID} {
		server := &mockSourceServer{}
		mux := http.NewServeMux()
		wiretest.HandlePluginLifecycle(mux)
		mux.Handle(numenv1connect.NewSearchSourceServiceHandler(server))
		listening := httptest.NewServer(mux)
		t.Cleanup(listening.Close)
		servers[id], ports[id] = server, wiretest.GetPort(t, listening)

		dir := filepath.Join(root, id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		text := `{"id": "` + id + `", "name": "` + id + `", "version": "1.0.0", "capabilities": ["search.source"],
			"targets": ["desktop.notes"], "backend": {"entrypoint": "bin/run"}}`
		if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes", root)
	if err := host.Management.Discovery.Discover(); err != nil {
		t.Fatal(err)
	}
	processes := make(chan *exec.Cmd, 4)
	for range cap(processes) {
		processes <- wiretest.StartSleepProcess(t)
	}
	host.Supervision.Processes.SetLauncher(func(_ context.Context, p manifest.DiscoveredPlugin, _ int, _ string) (*os.Process, io.ReadCloser, error) {
		return (<-processes).Process, wiretest.GetReadyOutput(ports[p.Manifest.ID]), nil
	})
	return twoSources{roles: pluginhost.Join(host), servers: servers}
}

func (s twoSources) openSource(t *testing.T, chosen string) *sourcebridge.Source {
	t.Helper()
	binding := sourcebridge.Binding{
		Activator:  s.roles,
		Plugins:    sourcebridge.PluginAccess{PluginLookup: s.roles, ConfigWatcher: s.roles},
		ReadChoice: func() (string, error) { return chosen, nil },
		Chunks:     &sourcebridge.ChunkTokens{},
	}
	source, closeSource, err := binding.OpenSource(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := closeSource(); err != nil {
			t.Error(err)
		}
	})
	return source
}

func TestOnlyTheSourceTheSettingChoosesIsAsked(t *testing.T) {
	sources := startTwoSources(t)

	source := sources.openSource(t, onDeviceSourceID)

	if source == nil {
		t.Fatal("no source was opened for the chosen plugin")
	}
	if _, err := source.EmbedQueries(t.Context(), []string{"tides of the inner sea"}); err != nil {
		t.Fatal(err)
	}
	if calls := sources.servers[remoteSourceID].describeCalls.Load(); calls != 0 {
		t.Errorf("the source the setting does not choose was asked %d times", calls)
	}
	if calls := sources.servers[onDeviceSourceID].describeCalls.Load(); calls != 1 {
		t.Errorf("the chosen source was asked for its description %d times, want 1", calls)
	}
}

func TestTheChoiceOfNoSourceOpensNoneAndAsksNoPlugin(t *testing.T) {
	sources := startTwoSources(t)

	source := sources.openSource(t, "")

	if source != nil {
		t.Fatal("a source was opened while the setting chooses none")
	}
	for id, server := range sources.servers {
		if calls := server.describeCalls.Load(); calls != 0 {
			t.Errorf("%s was asked %d times while the setting chooses none", id, calls)
		}
	}
}

func TestAChosenPluginThatIsNotInstalledOpensNoSource(t *testing.T) {
	sources := startTwoSources(t)

	source := sources.openSource(t, "md.numen.absent")

	if source != nil {
		t.Fatal("a source was opened for a plugin that is not installed")
	}
	for id, server := range sources.servers {
		if calls := server.describeCalls.Load(); calls != 0 {
			t.Errorf("%s was asked %d times in place of the chosen plugin", id, calls)
		}
	}
}
