package editor

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/run"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

// routedPlugins records the requests forwarded on the plugin route.
type routedPlugins struct {
	routed []string
	frames map[string][]string
	vaults []string
}

func (p *routedPlugins) ListFrameOrigins() []string {
	var out []string
	for _, origins := range p.frames {
		out = append(out, origins...)
	}
	return out
}

func (p *routedPlugins) GetFrameOrigins(pluginID string) []string { return p.frames[pluginID] }

func (p *routedPlugins) CanServe(string) bool { return false }

func (p *routedPlugins) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	http.Error(w, "no plugin serves this service", http.StatusNotFound)
}

func (p *routedPlugins) ServeRoute(w http.ResponseWriter, r *http.Request) {
	p.routed = append(p.routed, r.URL.RequestURI())
	p.vaults = append(p.vaults, r.Header.Get("Numen-Vault"))
	w.Header().Set("Content-Type", "image/jpeg")
	if _, err := io.WriteString(w, "page bytes"); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func TestPluginRouteReachesThePluginServices(t *testing.T) {
	t.Parallel()
	plugins := &routedPlugins{}
	services := newBareServices()
	services.PluginServices = plugins
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler()))
	t.Cleanup(server.Close)

	resp := fetch(t, server.Client(), server.URL+"/plugin/org.example.reader/pages/2?path=a.pdf")
	body := resp.Body

	if resp.StatusCode != http.StatusOK || string(body) != "page bytes" {
		t.Fatalf("answered %d %q", resp.StatusCode, body)
	}
	if !slices.Equal(plugins.routed, []string{"/plugin/org.example.reader/pages/2?path=a.pdf"}) {
		t.Errorf("forwarded %q", plugins.routed)
	}
}

func TestPluginRouteNamesTheVaultTheWindowShows(t *testing.T) {
	t.Parallel()
	plugins := &routedPlugins{}
	state := newTestWindow(run.NewTasks(), nil, nil)
	state.Runtime.SetVault(domain.Vault{ID: "v-garden", Path: "/vaults/Garden"})
	services := createServices(state)
	services.PluginServices = plugins
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler()))
	t.Cleanup(server.Close)

	fetch(t, server.Client(), server.URL+"/plugin/org.example.reader/pages/2?path=a.sample")

	if !slices.Equal(plugins.vaults, []string{"v-garden"}) {
		t.Errorf("forwarded with the vaults %q, want v-garden", plugins.vaults)
	}
}

func TestPluginRouteIsNotServedByANarrowBuild(t *testing.T) {
	t.Parallel()
	plugins := &routedPlugins{}
	services := newBareServices()
	services.PluginServices = plugins
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler(), numenv1connect.NoteServiceName))
	t.Cleanup(server.Close)

	resp := fetch(t, server.Client(), server.URL+"/plugin/org.example.reader/pages/2")

	if resp.StatusCode != http.StatusNotFound || len(plugins.routed) != 0 {
		t.Errorf("answered %d, forwarded %q", resp.StatusCode, plugins.routed)
	}
}

func TestPluginRouteServesAFolderFileAndForwardsTheRest(t *testing.T) {
	t.Parallel()
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "manifest.json"), []byte(`{"id":"org.example.reader"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	plugins := &routedPlugins{}
	services := newBareServices()
	services.PluginServices = plugins
	services.getPluginDir = func(id string) (string, bool) { return folder, id == "org.example.reader" }
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler()))
	t.Cleanup(server.Close)

	for path, want := range map[string]string{
		"/plugin/org.example.reader/manifest.json": `{"id":"org.example.reader"}`,
		"/plugin/org.example.reader/pages/2":       "page bytes",
	} {
		resp := fetch(t, server.Client(), server.URL+path)
		body := resp.Body
		if resp.StatusCode != http.StatusOK || string(body) != want {
			t.Errorf("%s answered %d %q, want %q", path, resp.StatusCode, body, want)
		}
	}
	if !slices.Equal(plugins.routed, []string{"/plugin/org.example.reader/pages/2"}) {
		t.Errorf("forwarded %q", plugins.routed)
	}
}

type servingPlugins struct{ routedPlugins }

func (p *servingPlugins) CanServe(string) bool { return true }

func (p *servingPlugins) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	if _, err := io.WriteString(w, "served by the plugin"); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func TestNarrowBuildServesTheServiceOfAPluginItNames(t *testing.T) {
	t.Parallel()
	services := newBareServices()
	services.PluginServices = &servingPlugins{}
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler(), numenv1connect.NoteServiceName, "md.numen.sync"))
	t.Cleanup(server.Close)

	named := fetch(t, server.Client(), server.URL+"/md.numen.sync/FetchFile")
	other := fetch(t, server.Client(), server.URL+"/md.numen.other/Call")

	if named.StatusCode != http.StatusOK || string(named.Body) != "served by the plugin" {
		t.Errorf("the named service answered %d %q", named.StatusCode, named.Body)
	}
	if other.StatusCode == http.StatusOK {
		t.Errorf("a service the build does not name answered %d", other.StatusCode)
	}
}

func TestNarrowBuildServesEveryPluginServiceWhenItNamesAll(t *testing.T) {
	t.Parallel()
	services := newBareServices()
	services.PluginServices = &servingPlugins{}
	server := httptest.NewServer(services.NewHandler(http.NotFoundHandler(), numenv1connect.NoteServiceName, AllPluginServices))
	t.Cleanup(server.Close)

	answer := fetch(t, server.Client(), server.URL+"/md.numen.any/Call")

	if answer.StatusCode != http.StatusOK || string(answer.Body) != "served by the plugin" {
		t.Errorf("a plugin service answered %d %q", answer.StatusCode, answer.Body)
	}
}
