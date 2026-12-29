package main

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/shell"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/ensureindexed"
	"github.com/jiva-studio/numen/libs/core/platform"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

func getNotes() map[string]string {
	return map[string]string{
		"Leaf mold.md":   "# Leaf mold\n\nCompost made of fallen leaves alone.\n",
		"garden/Beds.md": "# Beds\n\n[[Leaf mold]] goes on in autumn.\n",
	}
}

type testInstallation struct {
	cfg      container.Config
	services platform.Installation
}

func makeConfigWithVaults(t *testing.T) (testInstallation, []domain.Vault) {
	t.Helper()

	state := t.TempDir()
	cfg := container.Config{
		Paths: container.Paths{IndexPath: filepath.Join(state, "index.db"), RegistryPath: filepath.Join(state, "vaults.json")},
	}
	execution, preferences, endpoints := container.PreparePluginHost(nil, nil, nil, false)
	install := testInstallation{cfg: cfg, services: platform.Installation{
		Execution: execution, Preferences: preferences, Endpoints: endpoints, Resources: container.NewResources(),
	}}
	return install, []domain.Vault{addVaultOf(t, install, "One"), addVaultOf(t, install, "Two")}
}

func openShell(t *testing.T, install testInstallation) *shell.API {
	t.Helper()

	services := install.services
	opening := container.ShellRequest{
		Target: platform.TargetCards,
		Log:    container.ShellLog{Out: io.Discard, Label: "flashcards", Notify: func(string) {}},
	}
	started, err := install.cfg.OpenShell(services.Execution, services.Preferences, services.Endpoints, services.Resources, t.Context(), opening)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		started.CloseVaults()
		started.CloseRuns()
		if err := started.CloseIndex(); err != nil {
			t.Error(err)
		}
	})
	return started.API
}

func addVaultOf(t *testing.T, install testInstallation, name string) domain.Vault {
	t.Helper()

	root := t.TempDir()
	for name, body := range getNotes() {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	ensure, err := install.cfg.OpenEnsureRegistered(install.services.Resources)
	if err != nil {
		t.Fatal(err)
	}
	added, err := ensure.Execute(root, name, false)
	if err != nil {
		t.Fatal(err)
	}
	return added
}

func waitForIndex(t *testing.T, api *shell.API, vault domain.Vault) {
	t.Helper()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	deadline := time.After(10 * time.Second)
	for {
		state, err := api.EnsureIndexed(t.Context(), vault)
		if err != nil {
			t.Fatal(err)
		}
		if state.Status == plugin.IndexFailed {
			t.Fatalf("the window read no vault into the index, got %+v", state)
		}
		if state.Status == plugin.Indexed {
			return
		}
		select {
		case <-ticker.C:
		case <-deadline:
			t.Fatalf("vault %q did not finish indexing, last state %+v", vault, state)
		}
	}
}

func getAppSetting(t *testing.T, client numenv1connect.SettingsServiceClient, key string) string {
	t.Helper()
	answer, err := client.GetSettings(t.Context(), connect.NewRequest(&v1.GetSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range answer.Msg.GetApp() {
		if one.GetKey() == key {
			return one.GetValueJson()
		}
	}
	t.Fatalf("the settings of the window do not hold %s", key)
	return ""
}

func waitForSettingChange(t *testing.T, changes *connect.ServerStreamForClient[v1.WatchSettingsResponse], path string) {
	t.Helper()
	for changes.Receive() {
		for _, one := range changes.Msg().GetSettings() {
			if strings.Join(one.GetKeyPath(), ".") == path {
				return
			}
		}
	}
	t.Fatalf("the window did not report a change of %s: %v", path, changes.Err())
}

func TestTheWindowReadsWritesAndFollowsTheLanguageOfTheSettingsFile(t *testing.T) {
	const language = "appearance.language"
	install, _ := makeConfigWithVaults(t)
	install.cfg.SettingsPath = filepath.Join(t.TempDir(), "numen.json")
	page := httptest.NewServer(openShell(t, install).NewHandler(http.NotFoundHandler()))
	t.Cleanup(page.Close)
	client := numenv1connect.NewSettingsServiceClient(page.Client(), page.URL)
	if got := getAppSetting(t, client, language); got != `"system"` {
		t.Errorf("the language is %s before a choice, want system", got)
	}
	ctx, stop := context.WithTimeout(t.Context(), 10*time.Second)
	defer stop()
	changes, err := client.WatchSettings(ctx, connect.NewRequest(&v1.WatchSettingsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if !changes.Receive() {
		t.Fatal(changes.Err())
	}

	// The other application writes the file from its own process.
	if err := os.WriteFile(install.cfg.SettingsPath, []byte(`{"app":{"appearance":{"language":"ru"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	waitForSettingChange(t, changes, "app."+language)
	if got := getAppSetting(t, client, language); got != `"ru"` {
		t.Errorf("the language is %s after a write of the file, want ru", got)
	}

	written := &v1.Setting{KeyPath: []string{"app", "appearance", "language"}, Value: `"en"`}
	if _, err := client.WriteSettings(t.Context(), connect.NewRequest(&v1.WriteSettingsRequest{Settings: []*v1.Setting{written}})); err != nil {
		t.Fatal(err)
	}
	if got := getAppSetting(t, client, language); got != `"en"` {
		t.Errorf("the language is %s after the window wrote it, want en", got)
	}
}

// The page resolves the links of a note against the vaults the application lists.
func TestTheFlashcardsPageResolvesTheLinksOfItsVaults(t *testing.T) {
	install, target := makeConfigWithVaults(t)
	api := openShell(t, install)
	waitForIndex(t, api, target[1])
	page := httptest.NewServer(api.NewHandler(http.NotFoundHandler()))
	t.Cleanup(page.Close)

	answer, err := numenv1connect.NewNoteServiceClient(page.Client(), page.URL).ResolveAddresses(t.Context(), connect.NewRequest(
		&v1.ResolveAddressesRequest{VaultId: string(target[1].ID), From: "garden/Beds.md", Text: "[[Leaf mold]] goes on in autumn."},
	))
	if err != nil {
		t.Fatal(err)
	}

	resolved := answer.Msg.GetResolvedAddresses()
	if len(resolved) != 1 || resolved[0].GetPath() != "Leaf mold.md" || resolved[0].GetVaultId() != string(target[1].ID) {
		t.Errorf("the link resolves to %v, want the note in the vault of the request", resolved)
	}
	if api.Window.Name != platform.TargetCards {
		t.Errorf("the name of the window is %q, want %q", api.Window.Name, platform.TargetCards)
	}
}

// The window binds the indexer of its vaults: a vault is read into the index, and the read is reported
// as a change.
func TestTheVaultIndexerIsBoundToTheWindow(t *testing.T) {
	install, target := makeConfigWithVaults(t)
	api := openShell(t, install)

	waitForIndex(t, api, target[0])

	moved, err := api.WatchIndexChanges(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	ensureindexed.NewReportRead(api.Runs, &api.Changes).Execute(target[0])
	select {
	case <-moved:
	case <-time.After(time.Second):
		t.Error("a vault read did not report a change")
	}
}

// The plugins receive every vault the installation holds, each keyed by its
// identity, and a vault that is not in the index is read into it when a plugin
// requests it.
func TestThePluginsAreLentTheVaultsOfTheInstallation(t *testing.T) {
	install, target := makeConfigWithVaults(t)
	res := install.services.Resources
	management, supervision, err := container.OpenPluginRoles(res, container.PluginHostRequest{
		Target: "md.numen.test", Dirs: []string{t.TempDir()}, Report: func(error) {},
		OnAccount: func(follow func(context.Context)) { follow(t.Context()) },
	})
	if err != nil {
		t.Fatal(err)
	}
	execution, preferences, endpoints := container.CreatePluginHost(management, supervision)
	install.services.Execution, install.services.Preferences, install.services.Endpoints = execution, preferences, endpoints
	openShell(t, install)
	lent := container.GetPluginEndpoint(endpoints).GetPluginVault()

	recognized, listErr := lent.Switch.GetVaults()
	linked, withErr := lent.Switch.With(target[1].ID)
	_, hasVault := lent.Switch.GetVault()
	state, stateErr := linked.Switch.EnsureIndexed(t.Context())

	if listErr != nil || len(recognized) != 2 || withErr != nil || hasVault {
		t.Fatalf("got %v (%v), %v and the window showing a vault: %v", recognized, listErr, withErr, hasVault)
	}
	if stateErr != nil || state.Status == plugin.IndexFailed {
		t.Errorf("a vault the window reads into the index stands as %+v (%v)", state, stateErr)
	}
}

// The page receives the plugins of the cards target and is served the
// files of their frontends.
func TestThePageLoadsThePluginsOfItsTarget(t *testing.T) {
	install, _ := makeConfigWithVaults(t)
	const id = "md.numen.example"
	root := t.TempDir()
	dir := filepath.Join(root, id)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"id":"md.numen.example","name":"Example","version":"1.0.0","protocol":1,"targets":["desktop.cards"],"frontend":{},"contributes":{"feature":"Example","category":"views"}}`
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	management, supervision, err := container.OpenPluginRoles(install.services.Resources, container.PluginHostRequest{
		Target: platform.TargetCards, Dirs: []string{root}, Report: func(error) {},
	})
	if err != nil {
		t.Fatal(err)
	}
	install.services.Execution, install.services.Preferences, install.services.Endpoints = container.CreatePluginHost(management, supervision)
	api := openShell(t, install)
	listed, err := api.Frontends.ListPlugins(t.Context(), connect.NewRequest(&v1.ListPluginsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if plugins := listed.Msg.GetPlugins(); len(plugins) != 1 || plugins[0].GetId() != id {
		t.Fatalf("listed plugins %v, want %s", plugins, id)
	}
	response := httptest.NewRecorder()
	api.NewHandler(http.NotFoundHandler()).ServeHTTP(response, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/plugin/"+id+"/manifest.json", nil))
	if response.Code != http.StatusOK || response.Body.String() != manifest {
		t.Fatalf("plugin manifest response %d: %s", response.Code, response.Body.String())
	}
}
