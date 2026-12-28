package container

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	settingsadapter "github.com/jiva-studio/numen/libs/core/kernel/adapter/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/connectionwiring"
	"github.com/jiva-studio/numen/libs/core/kernel/container/internal/settingswiring"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

const (
	rowsPlugin     = "md.numen.sample.rows"
	rowsConnection = "c1f0a9e20"
	otherRowsID    = "c77b01d40"
)

const rowsManifest = `{
	"id": "` + rowsPlugin + `", "name": "Rows", "version": "1.0.0", "protocol": 1,
	"capabilities": [], "targets": ["desktop.notes"],
	"settings": [{"key": "connections", "type": "connections", "title": "Connections", "operations": ["llm.complete"], "max": 3}]
}`

const rowsInstallation = `{
	"connections": [
		{"id": "c1f0a9e20", "type": "gone.plugin/x", "name": "Work", "revision": 1},
		{"id": "c77b01d40", "type": "gone.plugin/x", "name": "Ollama", "revision": 1}
	],
	"` + rowsPlugin + `": {"connections": [
		{"connection": "c1f0a9e20", "model": "a"},
		{"connection": "c77b01d40", "model": "b"},
		{"connection": "c1f0a9e20", "model": "c"}
	]}
}`

type noNotices struct{}

func (noNotices) ReportSetAside(connection.SetAside) {}

func openRowsInstallation(t *testing.T) (TestInstallation, string) {
	t.Helper()
	plugins := t.TempDir()
	dir := filepath.Join(plugins, "rows")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(rowsManifest), 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(path, []byte(rowsInstallation), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := NewTestInstallation(Config{
		Paths: Paths{SettingsPath: path},
	}, newPluginHost(t, "desktop.notes", plugins))
	stored, err := cfg.Settings()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.SetSettings(t, stored)
	t.Cleanup(func() { UnsubscribeHost(cfg) })
	return cfg, path
}

const (
	kiteModel = "org.example.kite/cloud/Kite model"
	goneModel = "org.example.gone/cloud/Gone model"
)

func readSettingsWithNotesPlugin(t *testing.T, target string) settingsadapter.File {
	t.Helper()
	plugins := t.TempDir()
	path := filepath.Join(t.TempDir(), "numen.json")
	for file, content := range map[string]string{
		filepath.Join(plugins, "rows", "manifest.json"): strings.Replace(rowsManifest, `["desktop.notes"]`, `["desktop.notes", "desktop.cards"]`, 1),
		filepath.Join(plugins, "kite", "manifest.json"): `{
			"id": "org.example.kite", "name": "Kite", "version": "1.0.0", "protocol": 1,
			"capabilities": ["tools"], "targets": ["desktop.notes"], "backend": {"entrypoint": "bin/x"},
			"contributes": {
				"operations": [{"name": "llm.complete", "title": "complete text"}],
				"connectionTypes": [{"id": "cloud", "title": "Kite", "operations": ["llm.complete", "connections.detected"], "fields": []}]
			}
		}`,
		path: `{"` + rowsPlugin + `": {"connections": [{"connection": "` + kiteModel + `"}, {"connection": "` + goneModel + `"}]}}`,
	} {
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stored, err := NewTestInstallation(Config{Paths: Paths{SettingsPath: path}}, newPluginHost(t, target, plugins)).Settings()
	if err != nil {
		t.Fatal(err)
	}
	return stored
}

func TestReadAcceptsARowOfADetectedConnectionOfAPluginOfAnotherTarget(t *testing.T) {
	t.Parallel()
	for _, target := range []string{"desktop.notes", "desktop.cards"} {
		t.Run(target, func(t *testing.T) {
			t.Parallel()

			stored := readSettingsWithNotesPlugin(t, target)

			if notices := stored.Header.Notices; len(notices) != 1 || notices[0].Params["connection"] != goneModel {
				t.Errorf("notices = %q, want one, for %s", notices, goneModel)
			}
			want := []any{map[string]any{"connection": kiteModel}}
			if rows := stored.Plugins[rowsPlugin]["connections"]; !reflect.DeepEqual(rows, want) {
				t.Errorf("rows in force = %v, want %v", rows, want)
			}
		})
	}
}

func TestTheConnectionsListWhereTheirRowsAre(t *testing.T) {
	t.Parallel()
	cfg, _ := openRowsInstallation(t)

	entries, err := connectionwiring.OpenConnectionUseCases(getConnectionPlugins(cfg.buildPluginInstall(), cfg.Execution), cfg.buildSettingsWiring(), cfg.buildVaultWiring()).List.Execute(t.Context())

	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 || len(entries[0].Uses) != 1 || entries[0].Uses[0].PluginID != rowsPlugin ||
		entries[0].Uses[0].PluginName != "Rows" || !slices.Equal(entries[0].Uses[0].Operations, []string{"llm.complete"}) {
		t.Errorf("uses of the first connection = %+v", entries[0].Uses)
	}
}

func TestDeletingAConnectionRemovesTheRowsThatNameItFromTheFile(t *testing.T) {
	t.Parallel()
	cfg, path := openRowsInstallation(t)

	useCases := connectionwiring.OpenConnectionUseCases(getConnectionPlugins(cfg.buildPluginInstall(), cfg.Execution), cfg.buildSettingsWiring(), cfg.buildVaultWiring())
	removed, err := useCases.Delete.Execute(t.Context(), rowsConnection)

	if err != nil {
		t.Fatal(err)
	}
	if len(removed) != 1 || removed[0].PluginID != rowsPlugin {
		t.Errorf("removed uses = %+v", removed)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), rowsConnection) {
		t.Errorf("the file still names the deleted connection:\n%s", raw)
	}
	if !strings.Contains(string(raw), otherRowsID) {
		t.Errorf("the row of the other connection is gone:\n%s", raw)
	}
}

func TestAWriteOfRowsThatNameNoConnectionIsRefused(t *testing.T) {
	t.Parallel()
	cfg, _ := openRowsInstallation(t)

	err := GetSettingsWriter(cfg)([]settingsdomain.Setting{{Path: []string{rowsPlugin, "connections"}, JSON: `[{"connection":"c00000000","model":"m"}]`}})

	if err == nil {
		t.Error("rows that name a connection that does not exist were written")
	}
}

func TestAPluginAsksTheRowsOfItsOwnSettingForAConnection(t *testing.T) {
	t.Parallel()
	cfg, _ := openRowsInstallation(t)
	connectionwiring.SetModelCalls(getConnectionPlugins(cfg.buildPluginInstall(), cfg.Execution), cfg.buildSettingsWiring(), cfg.buildVaultWiring(), noNotices{}.ReportSetAside)

	_, err := GetPluginEndpoint(cfg.Endpoints).GetModelCalls().Call(t.Context(), rowsPlugin, modelcall.Request{Operation: "llm.complete"}, func([]byte) error { return nil })

	var failed *connection.AllFailedError
	if !errors.As(err, &failed) {
		t.Fatalf("err = %v, want every row set aside: the rows are read from the settings", err)
	}
	tried := make([]string, 0, len(failed.Failures))
	for _, one := range failed.Failures {
		tried = append(tried, one.ConnectionName+": "+one.Reason)
	}
	want := []string{rowsConnection + ": type unavailable", otherRowsID + ": type unavailable", rowsConnection + ": type unavailable"}
	if !slices.Equal(tried, want) {
		t.Errorf("rows tried = %v, want %v in the order of the rows", tried, want)
	}
}

func TestAPluginWithoutRowsGetsNoConnection(t *testing.T) {
	t.Parallel()
	cfg, _ := openRowsInstallation(t)
	connectionwiring.SetModelCalls(getConnectionPlugins(cfg.buildPluginInstall(), cfg.Execution), cfg.buildSettingsWiring(), cfg.buildVaultWiring(), noNotices{}.ReportSetAside)

	_, err := GetPluginEndpoint(cfg.Endpoints).GetModelCalls().Call(t.Context(), "md.numen.sample.other", modelcall.Request{Operation: "llm.complete"}, func([]byte) error { return nil })

	if !errors.Is(err, connection.ErrNoConnection) {
		t.Errorf("err = %v, want ErrNoConnection", err)
	}
}

// A reader of the setting changes is notified that the connections changed once a connection is deleted.
func TestDeletingAConnectionTellsTheReadersOfTheSettings(t *testing.T) {
	t.Parallel()
	cfg, _ := openRowsInstallation(t)
	changes, stop := settingswiring.GetFeed(cfg.buildSettingsWiring()).Subscribe()
	t.Cleanup(stop)
	useCases := connectionwiring.OpenConnectionUseCases(getConnectionPlugins(cfg.buildPluginInstall(), cfg.Execution), cfg.buildSettingsWiring(), cfg.buildVaultWiring())

	if _, err := useCases.Delete.Execute(t.Context(), rowsConnection); err != nil {
		t.Fatal(err)
	}

	timeout := time.After(10 * time.Second)
	for {
		select {
		case batch := <-changes:
			if slices.ContainsFunc(batch, func(one settingsdomain.Setting) bool {
				return slices.Equal(one.Path, []string{settingsdomain.ConnectionsKey}) && !strings.Contains(one.JSON, rowsConnection)
			}) {
				return
			}
		case <-timeout:
			t.Fatal("the readers of the settings were not told that the connections changed")
		}
	}
}
