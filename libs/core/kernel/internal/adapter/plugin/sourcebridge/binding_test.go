package sourcebridge_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/searchsource"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/sourcebridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	// remoteSourceID sorts before onDeviceSourceID, as a second source installed later would.
	remoteSourceID   = "dev.example.atlas"
	onDeviceSourceID = "dev.example.lantern"
)

// installedSources is a host with installed search sources, each answered by its own server.
type installedSources struct {
	roles   pluginhost.Roles
	ids     []string
	servers map[string]*mockSourceServer
}

func startSources(t *testing.T, ids ...string) installedSources {
	t.Helper()
	root := t.TempDir()
	servers := map[string]*mockSourceServer{}
	ports := map[string]int{}
	for _, id := range ids {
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
	return installedSources{roles: pluginhost.Join(host), ids: ids, servers: servers}
}

// openSource chooses the source by the value of the setting and opens it.
func (s installedSources) openSource(t *testing.T, setting string) (*sourcebridge.Source, searchsource.Choice) {
	t.Helper()
	binding := sourcebridge.Binding{
		Activator:     s.roles,
		Plugins:       sourcebridge.PluginAccess{PluginLookup: s.roles, ConfigWatcher: s.roles},
		ReadSetting:   func() (string, error) { return setting, nil },
		ListInstalled: func() []string { return s.ids },
		Chunks:        &sourcebridge.ChunkTokens{},
	}
	choice, err := binding.ChooseSource()
	if err != nil {
		t.Fatal(err)
	}
	source, closeSource, err := binding.OpenSource(t.Context(), false, choice.PluginID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := closeSource(); err != nil {
			t.Error(err)
		}
	})
	return source, choice
}

func (s installedSources) checkNoneAsked(t *testing.T) {
	t.Helper()
	for id, server := range s.servers {
		if calls := server.describeCalls.Load(); calls != 0 {
			t.Errorf("%s was asked %d times", id, calls)
		}
	}
}

func TestOnlyTheSourceTheSettingChoosesIsAsked(t *testing.T) {
	sources := startSources(t, remoteSourceID, onDeviceSourceID)

	source, _ := sources.openSource(t, onDeviceSourceID)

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
	sources := startSources(t, remoteSourceID, onDeviceSourceID)

	source, choice := sources.openSource(t, searchsource.NoSource)

	if source != nil {
		t.Fatal("a source was opened while the setting chooses none")
	}
	if len(choice.Unchosen) != 0 {
		t.Errorf("unchosen %v while the setting chooses none, want none", choice.Unchosen)
	}
	sources.checkNoneAsked(t)
}

func TestAChosenPluginThatIsNotInstalledOpensNoSource(t *testing.T) {
	sources := startSources(t, remoteSourceID, onDeviceSourceID)

	source, _ := sources.openSource(t, "dev.example.absent")

	if source != nil {
		t.Fatal("a source was opened for a plugin that is not installed")
	}
	sources.checkNoneAsked(t)
}

func TestWithTheSettingUnsetTheOnlySourceIsOpened(t *testing.T) {
	sources := startSources(t, onDeviceSourceID)

	source, choice := sources.openSource(t, "")

	if source == nil || source.PluginID() != onDeviceSourceID {
		t.Fatalf("source %v, want the only installed source %s", source, onDeviceSourceID)
	}
	if len(choice.Unchosen) != 0 {
		t.Errorf("unchosen %v with one source, want none", choice.Unchosen)
	}
}

func TestWithTheSettingUnsetTwoSourcesOpenNoneAndAreLeftToChoose(t *testing.T) {
	sources := startSources(t, remoteSourceID, onDeviceSourceID)

	source, choice := sources.openSource(t, "")

	if source != nil {
		t.Fatal("a source was opened while two offer one and the setting chooses neither")
	}
	if want := []string{remoteSourceID, onDeviceSourceID}; !slices.Equal(choice.Unchosen, want) {
		t.Errorf("unchosen %v, want %v", choice.Unchosen, want)
	}
	sources.checkNoneAsked(t)
}

func TestWithTheSettingUnsetAndNoSourceInstalledNoneIsOpened(t *testing.T) {
	sources := startSources(t)

	source, choice := sources.openSource(t, "")

	if source != nil {
		t.Fatal("a source was opened while no plugin offers one")
	}
	if len(choice.Unchosen) != 0 {
		t.Errorf("unchosen %v with no source, want none", choice.Unchosen)
	}
}
