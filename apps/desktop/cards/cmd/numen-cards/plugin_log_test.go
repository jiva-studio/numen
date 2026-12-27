package main

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/platform"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"
)

const (
	listPlugin         = "md.numen.example.list"
	listPluginManifest = `{"id":"md.numen.example.list","name":"Shopping list","version":"1.0.0","protocol":1,"targets":["desktop.cards"],"backend":{"entrypoint":"bin/list"},"services":["md.numen.example.list"],"contributes":{"feature":"Shopping list","category":"views"}}`
)

type listLifecycle struct {
	numenv1connect.UnimplementedPluginLifecycleServiceHandler
}

func (listLifecycle) Ping(context.Context, *connect.Request[v1.PingRequest]) (*connect.Response[v1.PingResponse], error) {
	return connect.NewResponse(&v1.PingResponse{Protocol: 1}), nil
}

func (listLifecycle) Configure(context.Context, *connect.Request[v1.ConfigureRequest]) (*connect.Response[v1.ConfigureResponse], error) {
	return connect.NewResponse(&v1.ConfigureResponse{}), nil
}

func (listLifecycle) Shutdown(context.Context, *connect.Request[v1.ShutdownRequest]) (*connect.Response[v1.ShutdownResponse], error) {
	return connect.NewResponse(&v1.ShutdownResponse{}), nil
}

// serveListPlugin makes a backend that writes two entries to the log of the host at each call of its service.
func serveListPlugin(vars map[string]string) (http.Handler, error) {
	host := numenv1connect.NewLogServiceClient(http.DefaultClient, "http://127.0.0.1:"+vars["NUMEN_HOST_PORT"])
	mux := http.NewServeMux()
	mux.Handle(numenv1connect.NewPluginLifecycleServiceHandler(listLifecycle{}))
	mux.HandleFunc("/"+listPlugin+"/", func(w http.ResponseWriter, r *http.Request) {
		for _, entry := range []*v1.WriteLogRequest{
			{Level: v1.LogLevel_LOG_LEVEL_INFO, Message: "Milk is on the list"},
			{Level: v1.LogLevel_LOG_LEVEL_WARNING, Message: "Milk is on the list twice"},
		} {
			request := connect.NewRequest(entry)
			request.Header().Set("Authorization", "Bearer "+vars["NUMEN_PLUGIN_TOKEN"])
			if _, err := host.WriteLog(r.Context(), request); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
	})
	return mux, nil
}

func installListPlugin(t *testing.T, install testInstallation) testInstallation {
	t.Helper()
	management, supervision, err := container.OpenPluginRoles(install.services.Resources, container.PluginHostRequest{
		Target: platform.TargetCards, Dirs: []string{t.TempDir()}, Report: func(err error) { t.Error(err) },
		RegisterBuiltIn: func(registrar container.BuiltInRegistrar) error {
			return registrar.RegisterBuiltIn([]byte(listPluginManifest), serveListPlugin, nil)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	install.services.Execution, install.services.Preferences, install.services.Endpoints = container.CreatePluginHost(management, supervision)
	install.services.Preferences.SetStorage(t.TempDir(), t.TempDir())
	return install
}

func applySettings(t *testing.T, install testInstallation, content string) testInstallation {
	t.Helper()
	install.cfg.SettingsPath = filepath.Join(t.TempDir(), "numen.json")
	if err := os.WriteFile(install.cfg.SettingsPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	services := install.services
	applied, err := install.cfg.OpenApplySettings(services.Execution, services.Preferences, services.Resources).Execute(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	install.cfg = install.cfg.WithAppliedSettings(services.Execution, services.Preferences, services.Resources, applied)
	return install
}

func readLoggedMessages(t *testing.T, indexPath, source string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(filepath.Dir(indexPath), "logs", "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var messages []string
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		lines := bufio.NewScanner(file)
		for lines.Scan() {
			var entry struct{ Source, Message string }
			if err := json.Unmarshal(lines.Bytes(), &entry); err != nil {
				t.Fatal(err)
			}
			if entry.Source == source {
				messages = append(messages, entry.Message)
			}
		}
		if err := lines.Err(); err != nil {
			t.Fatal(err)
		}
		if err := file.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return messages
}

// An entry that a plugin of the window writes is in the log beside the index when its level is at least the
// level of the settings.
func TestAPluginOfTheWindowWritesToTheLog(t *testing.T) {
	install, _ := makeConfigWithVaults(t)
	install = applySettings(t, installListPlugin(t, install), `{"v":1,"app":{"logging":{"level":"warning"}}}`)
	api := openShell(t, install)
	t.Cleanup(func() {
		if err := container.StopPlugins(install.services.Execution.Watch, context.WithoutCancel(t.Context())); err != nil {
			t.Error(err)
		}
	})

	response := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/"+listPlugin+"/CheckList", nil)
	api.NewHandler(http.NotFoundHandler()).ServeHTTP(response, request)

	if response.Code != http.StatusOK {
		t.Errorf("the plugin answered %d: %s", response.Code, response.Body.String())
	}
	if got, want := readLoggedMessages(t, install.cfg.IndexPath, listPlugin), []string{"Milk is on the list twice"}; !slices.Equal(got, want) {
		t.Errorf("the log holds %q of the plugin, want %q", got, want)
	}
}
