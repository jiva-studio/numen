package supervision

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/storage"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type hostState struct {
	closed bool
	port   int
	opens  int
	closes int
	err    error
	ids    []string
}

func (h *hostState) IsClosed() bool { return h.closed }
func (h *hostState) GetPort() int   { return h.port }

func (h *hostState) Open(context.Context) (int, error) {
	h.opens++
	return 4100, h.err
}

func (h *hostState) Close(context.Context) error {
	h.closes++
	return h.err
}

func (h *hostState) ClearPlugin(id string) { h.ids = append(h.ids, id) }

type runtimeCatalog struct {
	Dependencies
	vars     map[string]string
	err      error
	canceled []string
}

func (c *runtimeCatalog) CanProvision(req manifest.DependencyRequirement) bool {
	return req.ID != "missing"
}

func (c *runtimeCatalog) Resolve(manifest.DependencyRequirement) (plugin.ResolvedDependency, plugin.DependencyState, error) {
	return plugin.ResolvedDependency{EnvVars: c.vars}, plugin.DependencyStateReady, c.err
}

func (c *runtimeCatalog) Provision(context.Context, manifest.DependencyRequirement, func(plugin.DependencyStatus)) (plugin.ResolvedDependency, error) {
	return plugin.ResolvedDependency{}, c.err
}

func (c *runtimeCatalog) Cancel(req manifest.DependencyRequirement) bool {
	c.canceled = append(c.canceled, req.ID)
	return true
}

func TestHostEndpointOpensOnlyWhenAvailableAndNeeded(t *testing.T) {
	host := &hostState{}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	ctx := t.Context()
	if port, err := services.OpenHostEndpoint(ctx); err != nil || port != 4100 || host.opens != 1 {
		t.Fatalf("port = %d, opens = %d, error = %v", port, host.opens, err)
	}
	host.port = 4200
	if port, err := services.OpenHostEndpoint(ctx); err != nil || port != host.port || host.opens != 1 {
		t.Errorf("existing port = %d, opens = %d, error = %v", port, host.opens, err)
	}
	host.closed, host.port = true, 0
	if port, err := services.OpenHostEndpoint(ctx); err != nil || port != 0 || host.opens != 1 {
		t.Errorf("closed host: port = %d, opens = %d, error = %v", port, host.opens, err)
	}
	services.ClearPlugin(mapsID)
	if err := services.CloseHostEndpoint(ctx); err != nil || !slices.Equal(host.ids, []string{mapsID}) || host.closes != 1 {
		t.Errorf("cleared = %v, closes = %d, error = %v", host.ids, host.closes, err)
	}
	services.getEndpoint = func() HostEndpoint { return nil }
	if port, err := services.OpenHostEndpoint(ctx); err != nil || port != 0 {
		t.Errorf("missing endpoint: port = %d, error = %v", port, err)
	}
	services.ClearPlugin(mapsID)
	if err := services.CloseHostEndpoint(ctx); err != nil {
		t.Error(err)
	}
}

func TestCancelDependenciesTargetsOnlyActiveDownloads(t *testing.T) {
	catalog := &runtimeCatalog{}
	services := NewServices(nil, nil, func() Dependencies { return catalog })
	var observed []string
	services.ObserveDependencies(func(req manifest.DependencyRequirement, _ plugin.DependencyStatus) {
		observed = append(observed, req.ID)
	})
	active := plugin.DependencyStatus{State: plugin.DependencyStateProvisioning}
	first := manifest.DependencyRequirement{ID: "first"}
	services.Observe(first, active)
	services.Observe(manifest.DependencyRequirement{ID: "second"}, active)
	services.Observe(first, plugin.DependencyStatus{State: plugin.DependencyStateReady})
	services.CancelDependencies()
	if !slices.Equal(observed, []string{"first", "second", "first"}) || !slices.Equal(catalog.canceled, []string{"second"}) {
		t.Errorf("observed = %v, canceled = %v", observed, catalog.canceled)
	}
}

func TestRuntimeVariablesRejectReservedAndInvalidNames(t *testing.T) {
	catalog := &runtimeCatalog{vars: map[string]string{"MODEL": "a", "CACHE": "b"}}
	services := NewServices(nil, nil, func() Dependencies { return catalog })
	processes := &Processes{services: services}
	requirements := []manifest.DependencyRequirement{{ID: "runtime"}}
	got, err := processes.GetRuntimeVars(t.Context(), requirements)
	if err != nil || !slices.Equal(got, []string{"CACHE=b", "MODEL=a"}) {
		t.Fatalf("variables = %v, error = %v", got, err)
	}
	for _, key := range []string{"NUMEN_VAULT_PATH", "NUMEN_RUN_MODE", "NUMEN_STORE", "NUMEN_PLUGIN_ID", "NUMEN_HOST_PORT", "bad-name", "1BAD"} {
		catalog.vars = map[string]string{key: "x"}
		if vars, err := processes.GetRuntimeVars(t.Context(), requirements); !errors.Is(err, ErrRuntimeUnavailable) || vars != nil {
			t.Errorf("%s: variables = %v, error = %v", key, vars, err)
		}
	}
}

func TestRuntimeFailuresPropagateToLaunchAndProvisioning(t *testing.T) {
	failure := errors.New("runtime failed")
	for _, tc := range []struct {
		catalog Dependencies
		id      string
		want    error
	}{
		{nil, "runtime", ErrRuntimeUnavailable},
		{&runtimeCatalog{}, "missing", ErrRuntimeUnavailable},
		{&runtimeCatalog{err: failure}, "runtime", failure},
	} {
		services := NewServices(nil, nil, func() Dependencies { return tc.catalog })
		processes := &Processes{services: services}
		reqs := []manifest.DependencyRequirement{{ID: tc.id}}
		if vars, err := processes.GetLaunchVars(t.Context(), mapsID, reqs, "", 0, mapsToken); !errors.Is(err, tc.want) || vars != nil {
			t.Errorf("launch variables = %v, error = %v", vars, err)
		}
		if err := processes.EnsureProvisioned(t.Context(), reqs); !errors.Is(err, tc.want) {
			t.Errorf("provisioning error = %v, want %v", err, tc.want)
		}
	}
}

func TestLaunchReportsEndpointFailureAndOmitsThePort(t *testing.T) {
	failure := errors.New("endpoint failed")
	host := &hostState{err: failure}
	services := NewServices(host, func() HostEndpoint { return host }, nil)
	services.SetRunMode("test")
	services.SetStore("store")
	var reported error
	report := func(err error) { reported = err }
	files := storage.New(report, func(string) string { return "1.0.0" })
	processes := &Processes{services: services, storage: files, report: report}
	vars, err := processes.GetLaunchVars(t.Context(), mapsID, nil, "", 0, mapsToken)
	if err != nil || !errors.Is(reported, failure) || slices.Contains(vars, "NUMEN_HOST_PORT=4100") ||
		!slices.Contains(vars, "NUMEN_RUN_MODE=test") || !slices.Contains(vars, "NUMEN_STORE=store") {
		t.Errorf("variables = %v, error = %v, reported = %v", vars, err, reported)
	}
}

func TestBuiltInLaunchPropagatesPreparationAndHandlerErrors(t *testing.T) {
	host := &hostState{}
	catalog := &runtimeCatalog{}
	services := NewServices(host, func() HostEndpoint { return host }, func() Dependencies { return catalog })
	sups := NewSupervisors(func(error) {}, func(string) {})
	files := storage.New(func(error) {}, func(string) string { return "1.0.0" })
	processes := NewProcesses(sups, testsupport.NewClock(), func(error) {}, services, files, nil)
	plug := manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: mapsID}}
	sup := sups.Register(plug)
	failure := errors.New("handler failed")
	launch := Launch{Plugin: plug, BuiltIn: &BuiltIn{Serve: func(map[string]string) (http.Handler, error) {
		return nil, failure
	}}}
	if endpoint, err := processes.startBuiltIn(t.Context(), launch, sup, mapsToken); !errors.Is(err, failure) || !IsNoEndpoint(endpoint) {
		t.Errorf("handler error = %+v, %v", endpoint, err)
	}
	launch.Requirements = []manifest.DependencyRequirement{{ID: "missing"}}
	if _, err := processes.startBuiltIn(t.Context(), launch, sup, mapsToken); !errors.Is(err, ErrRuntimeUnavailable) {
		t.Errorf("missing runtime = %v", err)
	}
	launch.Requirements = nil
	launch.Plugin.Manifest.ID = "../invalid"
	if _, err := processes.startBuiltIn(t.Context(), launch, sup, mapsToken); err == nil || errors.Is(err, failure) {
		t.Errorf("invalid storage = %v", err)
	}
}

func TestRuntimeExportRejectsInvalidEnvironmentValues(t *testing.T) {
	const key = "NUMEN_TEST_RUNTIME"
	t.Setenv(key, "initial")
	catalog := &runtimeCatalog{vars: map[string]string{key: "value"}}
	services := NewServices(nil, nil, func() Dependencies { return catalog })
	processes := &Processes{services: services}
	reqs := []manifest.DependencyRequirement{{ID: "runtime"}}
	if _, err := exportRuntimeVars(t.Context(), processes, reqs); err != nil || os.Getenv(key) != "value" {
		t.Errorf("export = %v, variable = %q", err, os.Getenv(key))
	}
	catalog.vars[key] = "invalid\x00value"
	if _, err := exportRuntimeVars(t.Context(), processes, reqs); err == nil {
		t.Error("export accepted a variable with an embedded NUL")
	}
}

func TestBuiltInShutdownReportsFailureAndRemovesTheClient(t *testing.T) {
	sups := NewSupervisors(func(error) {}, func(string) {})
	sups.Clients().Add(mapsToken, transport.NewInProcessTransport(http.NotFoundHandler()))
	var reported error
	processes := &Processes{sups: sups, report: func(err error) { reported = err }}
	shutdownBuiltIn(t.Context(), processes, transport.Endpoint{Host: "inprocess", Token: mapsToken})
	if reported == nil || sups.Clients().Has(mapsToken) {
		t.Errorf("reported = %v, registered = %t", reported, sups.Clients().Has(mapsToken))
	}
}
