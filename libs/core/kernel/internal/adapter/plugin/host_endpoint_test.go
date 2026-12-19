package plugin_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/process"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/transport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func newHostOfProviders(t *testing.T) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Second); err != nil {
			t.Error(err)
		}
	})
	for _, id := range []string{"md.numen.provider-c", "md.numen.provider-a", "md.numen.provider-b"} {
		setPlugin(host.Management, id, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
			ID:           id,
			Capabilities: []string{bridge.CapabilitySearchSource},
		}})
	}
	return host
}

// Of several enabled plugins with the capability, the one with the lowest id is
// found, at every lookup.
func TestFindPluginByCapability_SelectsLowestID(t *testing.T) {
	host := newHostOfProviders(t)
	for range 100 {
		byCapability, ok := host.Management.Registry.FindPluginByCapability(bridge.CapabilitySearchSource)
		if !ok || byCapability.Manifest.ID != "md.numen.provider-a" {
			t.Fatalf("by capability found %q, %v", byCapability.Manifest.ID, ok)
		}
	}

	host.Management.Settings.SetSettings(map[string]map[string]any{"md.numen.provider-a": {plugin.SettingEnabled: false}})
	if found, _ := host.Management.Registry.FindPluginByCapability(bridge.CapabilitySearchSource); found.Manifest.ID != "md.numen.provider-b" {
		t.Errorf("with the lowest disabled, found %q", found.Manifest.ID)
	}
}

func TestHasCapabilityReadsTheManifestOfThePlugin(t *testing.T) {
	host := newHostOfProviders(t)
	setPlugin(host.Management, "org.example.mirror", manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
		ID: "org.example.mirror", Capabilities: []string{bridge.CapabilityVaultProvider},
	}})

	for _, tc := range []struct {
		pluginID, capability string
		want                 bool
	}{
		{"org.example.mirror", bridge.CapabilityVaultProvider, true},
		{"md.numen.provider-a", bridge.CapabilityVaultProvider, false},
		{"md.numen.provider-a", bridge.CapabilitySearchSource, true},
		{"org.example.unknown", bridge.CapabilityVaultProvider, false},
	} {
		if got := host.Management.Registry.HasCapability(tc.pluginID, tc.capability); got != tc.want {
			t.Errorf("%s has %s: %v, want %v", tc.pluginID, tc.capability, got, tc.want)
		}
	}
}

func TestHost_ListsPluginsInIDOrder(t *testing.T) {
	host := newHostOfProviders(t)
	want := []string{"md.numen.provider-a", "md.numen.provider-b", "md.numen.provider-c"}
	for range 20 {
		var items, infos, statuses []string
		for _, p := range host.Management.Registry.ListPlugins() {
			items = append(items, p.Manifest.ID)
		}
		for _, info := range host.Management.Registry.GetPluginInfos() {
			infos = append(infos, info.ID)
		}
		for _, status := range host.Management.Registry.GetPluginStatuses() {
			statuses = append(statuses, status.ID)
		}
		for name, got := range map[string][]string{"plugins": items, "infos": infos, "statuses": statuses} {
			if !slices.Equal(got, want) {
				t.Fatalf("%s listed %v, want %v", name, got, want)
			}
		}
	}
}

func TestHostEvictIdleKeepsAPluginIdleForLessThanTheThreshold(t *testing.T) {
	tmp := t.TempDir()
	wiretest.CreateTestPluginTree(t, tmp)

	host := newDiscoveredHostAt(t, testsupport.GetMachine(), tmp)

	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))

	ctx := t.Context()
	if _, err := host.Management.Activation.EnsureActive(ctx, "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}

	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())

	evicted := host.Management.Teardown.EvictIdle(ctx, supervision.IdleThreshold, 50*time.Millisecond)
	if len(evicted) != 0 {
		t.Fatalf("expected 0 evicted before the idle threshold, got %v", evicted)
	}
	sup := supervisorOf(host.Management, "org.example.sample")
	if state := sup.GetState(); state != lifecycle.StateIdle {
		t.Errorf("expected supervisor to stay StateIdle, got %v", state)
	}

	if err := host.Management.Teardown.TeardownAll(ctx, 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}
}

// TestHelperProcessIdles is the body of the child process the launcher starts; it does nothing in a normal run.
func TestHelperProcessIdles(t *testing.T) { wiretest.RunIdleChild(t) }

// runningPlugin is a plugin that the test host treats as running.
type runningPlugin struct {
	token string
	perms []string
}

func newRunningTestHost(t *testing.T, plugins map[string]runningPlugin) *pluginhost.Host {
	t.Helper()
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	for id, one := range plugins {
		sup := lifecycle.New(nil)
		sup.Permissions.Set(one.perms)
		putSupervisor(host.Management, id, sup)
		putEndpoint(host.Management, id, transport.Endpoint{Host: "127.0.0.1", Port: 1, Token: one.token})
	}
	return host
}

// The host names a running plugin by the token it was launched with.
func TestHost_GetPluginIDByToken(t *testing.T) {
	host := newRunningTestHost(t, map[string]runningPlugin{
		"md.numen.a": {"token-a", []string{manifest.PermissionIndexRead}},
		"md.numen.b": {"token-b", nil},
		"md.numen.c": {"", nil},
	})

	for token, want := range map[string]string{"token-a": "md.numen.a", "token-b": "md.numen.b"} {
		if got, found := host.Management.Activation.GetPluginIDByToken(token); !found || got != want {
			t.Errorf("token %q names %q, %v; want %q", token, got, found, want)
		}
	}
	for _, token := range []string{"", "token-", "token-ab", "other"} {
		if got, found := host.Management.Activation.GetPluginIDByToken(token); found {
			t.Errorf("token %q names %q", token, got)
		}
	}
	if err := host.Management.Activation.CheckPluginPermission("md.numen.b", manifest.PermissionIndexRead); !errors.Is(err, plugindomain.ErrPermissionDenied) {
		t.Errorf("a plugin without the permission was allowed: %v", err)
	}
	if err := host.Management.Activation.CheckPluginPermission("md.numen.a", manifest.PermissionIndexRead); err != nil {
		t.Errorf("a plugin with the permission failed: %v", err)
	}
}

// The host endpoint serves only once something answers the calls on models, and
// stops when the host does.
func TestHost_OpenHostEndpointServesOnceModelCallsSet(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	if got, err := host.Supervision.Services.OpenHostEndpoint(t.Context()); err != nil || got != 0 {
		t.Fatalf("without model calls: port %d, %v", got, err)
	}

	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })
	first, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || first <= 0 {
		t.Fatalf("with model calls: port %d, %v", first, err)
	}
	again, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil || again != first {
		t.Errorf("a second call opened port %d, %v, want %d", again, err, first)
	}

	if err := host.Management.Teardown.TeardownAll(t.Context(), time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if got, err := host.Supervision.Services.OpenHostEndpoint(t.Context()); got != 0 {
		t.Errorf("a closed host opened port %d, %v", got, err)
	}
}

// The port is passed to a plugin process in its environment only while the
// endpoint serves, and the token is the one issued at launch.
func TestGetPluginVars_CarriesHostPort(t *testing.T) {
	with := process.GetPluginVars("md.numen.a", process.LaunchEnvironment{Port: 5, HostPort: 7777, Token: "t"})
	if !slices.Contains(with, "NUMEN_HOST_PORT=7777") || !slices.Contains(with, "NUMEN_PLUGIN_TOKEN=t") {
		t.Errorf("environment %v lacks the host port or the token", with)
	}
	defaultVars := process.GetPluginVars("md.numen.a", process.LaunchEnvironment{Port: 5, Token: "t"})
	for _, entry := range defaultVars {
		if strings.HasPrefix(entry, "NUMEN_HOST_PORT=") {
			t.Errorf("environment %v names a host that is not serving", defaultVars)
		}
	}
	for _, entry := range defaultVars {
		if strings.HasPrefix(entry, "NUMEN_RUN_MODE=") {
			t.Errorf("environment %v names a run mode the host is not in", defaultVars)
		}
	}
	if mock := process.GetPluginVars("md.numen.a", process.LaunchEnvironment{Port: 5, Token: "t", RunMode: "mock"}); !slices.Contains(mock, "NUMEN_RUN_MODE=mock") {
		t.Errorf("environment %v lacks the run mode", mock)
	}
}

// A plugin process launched while the host endpoint serves receives its port.
func TestGetLaunchVars_ReportsHostPort(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	lender, _ := lendEndpoint(host, hostendpoint.Address)
	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })

	vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
	if err != nil {
		t.Fatal(err)
	}
	served, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if want := fmt.Sprintf("NUMEN_HOST_PORT=%d", served); served == 0 || !slices.Contains(vars, want) {
		t.Errorf("environment %v lacks %s", vars, want)
	}
}

// An endpoint that cannot start is reported and does not stop a plugin from launching.
func TestGetLaunchVars_HostEndpointStartFailureDoesNotStopLaunch(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	lender, _ := lendEndpoint(host, "127.0.0.1:-1")
	lender.Update(func(l *hostendpoint.Lent) { l.ModelCalls = noModelCalls{} })
	var reported []error
	host.Supervision.Failures.SetErrorHandler(func(err error) { reported = append(reported, err) })

	vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
	if err != nil {
		t.Fatalf("the launch failed: %v", err)
	}
	for _, entry := range vars {
		if strings.HasPrefix(entry, "NUMEN_HOST_PORT=") {
			t.Errorf("environment %v names a host that is not serving", vars)
		}
	}
	if len(reported) != 1 || !strings.Contains(reported[0].Error(), "md.numen.a") {
		t.Errorf("reported %v", reported)
	}
}

// The host endpoint binds the loopback interface and rejects any address that
// would bind more.
func TestHost_EndpointBindsLoopbackOnly(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	for _, address := range []string{":0", "0.0.0.0:0", "[::]:0", "localhost:0", "192.168.1.5:0", "127.0.0.1", ""} {
		endpoint, err := hostendpoint.Open(t.Context(), address, lentCallers(host), hostendpoint.AccountCalls{})
		if err == nil {
			if closeErr := endpoint.Close(t.Context()); closeErr != nil {
				t.Error(closeErr)
			}
			t.Errorf("address %q was bound", address)
		}
	}
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	if hostendpoint.Address != "127.0.0.1:0" {
		t.Errorf("a host listens on %q by default", hostendpoint.Address)
	}
	endpoint, err := hostendpoint.Open(t.Context(), hostendpoint.Address, lentCallers(host), hostendpoint.AccountCalls{})
	if err != nil {
		t.Fatal(err)
	}
	if err := endpoint.Close(t.Context()); err != nil {
		t.Error(err)
	}
}

func TestHostProcessLimitsConfig(t *testing.T) {
	supervision := pluginhost.New(t, testsupport.GetMachine(), "test").Supervision
	if supervision.Processes.GetProcessLimits() != process.DefaultLimits() {
		t.Fatalf("NewHost holds %v, want the default limits", supervision.Processes.GetProcessLimits())
	}

	customLimits := process.Limits{CPULimitSeconds: 60}
	supervision.Processes.SetProcessLimits(customLimits)
	limits := supervision.Processes.GetProcessLimits()

	if limits != customLimits {
		t.Fatalf("got %v, want %v", limits, customLimits)
	}
}

// A plugin process learns the store the application was installed from, and nothing without one.
func TestGetLaunchVars_CarriesTheStore(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	launch := func() []string {
		t.Helper()
		vars, err := host.Supervision.Processes.GetLaunchVars(t.Context(), "md.numen.a", nil, host.Management.Mode.GetVaultPath(), 5, "t")
		if err != nil {
			t.Fatal(err)
		}
		return vars
	}

	for _, entry := range launch() {
		if strings.HasPrefix(entry, "NUMEN_STORE=") {
			t.Errorf("environment %v names a store the application was not installed from", entry)
		}
	}
	host.Supervision.Services.SetStore("snap")
	if vars := launch(); !slices.Contains(vars, "NUMEN_STORE=snap") {
		t.Errorf("environment %v lacks the store", vars)
	}
}
