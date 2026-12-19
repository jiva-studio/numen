package plugin_test

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/eventbus"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/wiretest"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func newRunningHost(t *testing.T) (*pluginhost.Host, <-chan struct{}) {
	t.Helper()
	host := newDiscoveredHost(t)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive failed: %v", err)
	}
	host.Management.Activation.Release("org.example.sample", endpointOf(host.Management, "org.example.sample").Token, getTestHolder())
	return host, supervisorOf(host.Management, "org.example.sample").GetExitSignal()
}

func waitForProcessExit(t *testing.T, exited <-chan struct{}) {
	t.Helper()
	select {
	case <-exited:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for the process to exit")
	}
}

func TestAShutDownHostDoesNotStartPluginsAgain(t *testing.T) {
	host := newDiscoveredHost(t)
	var started atomic.Int32
	host.Supervision.Processes.SetLauncher(startSleepLauncher(t, &started, nil))

	if err := host.Management.Teardown.TeardownAll(t.Context(), 50*time.Millisecond); err != nil {
		t.Fatalf("TeardownAll failed: %v", err)
	}

	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); !errors.Is(err, plugin.ErrHostClosed) {
		t.Fatalf("expected plugin.ErrHostClosed, got %v", err)
	}
	if started.Load() != 0 {
		t.Fatalf("a plugin was launched after shutdown")
	}
}

func TestClosingTheEventBusWaitsForDispatchesInFlight(t *testing.T) {
	clk := testsupport.NewClock()
	bus := eventbus.New(nil, clk, time.Millisecond, 10*time.Millisecond, nil)
	entered := make(chan struct{})
	release := make(chan struct{})
	bus.Subscribe("onSlow", func(_ context.Context, _ string) error {
		close(entered)
		<-release
		return nil
	})

	bus.Publish("onSlow")
	advanced := make(chan struct{})
	go func() {
		defer close(advanced)
		clk.Advance(time.Millisecond)
	}()
	<-entered

	closed := make(chan error, 1)
	go func() { closed <- bus.Close(t.Context()) }()

	select {
	case err := <-closed:
		t.Fatalf("Close returned while a dispatch was in flight: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if err := <-closed; err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	<-advanced
}

func TestADisabledPluginIsStopped(t *testing.T) {
	host, exited := newRunningHost(t)

	if err := setEnabled(t.Context(), host, "org.example.sample", false); err != nil {
		t.Fatalf("switching the plugin failed: %v", err)
	}

	waitForProcessExit(t, exited)
	if state := supervisorOf(host.Management, "org.example.sample").GetState(); state != lifecycle.StateDormant {
		t.Fatalf("expected StateDormant, got %v", state)
	}
}

func TestApplyingTheEnabledSettingAsFalseStopsThePlugin(t *testing.T) {
	host, exited := newRunningHost(t)

	if err := updateSetting(t.Context(), host, "org.example.sample", "enabled", false); err != nil {
		t.Fatalf("applying the setting failed: %v", err)
	}

	if host.Management.Registry.IsPluginEnabled("org.example.sample") {
		t.Fatal("the plugin is still enabled after its enabled setting was cleared")
	}
	waitForProcessExit(t, exited)
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err == nil {
		t.Fatal("a disabled plugin was activated")
	}

	if err := setEnabled(t.Context(), host, "org.example.sample", true); err != nil {
		t.Fatalf("switching the plugin failed: %v", err)
	}
	if got := host.Management.Settings.GetPluginSettings("org.example.sample")["enabled"]; got != true {
		t.Fatalf("expected the enabled setting to follow the change, got %v", got)
	}
}

func TestSettingsLoadedAsDisabledDisableThePlugin(t *testing.T) {
	host := newDiscoveredHost(t)
	host.Management.Settings.SetSettings(map[string]map[string]any{"org.example.sample": {"enabled": false}})

	if host.Management.Registry.IsPluginEnabled("org.example.sample") {
		t.Fatal("expected the plugin to be disabled by its stored setting")
	}
	if _, ok := host.Management.Registry.GetPlugin("org.example.sample"); ok {
		t.Fatal("GetPlugin resolved a disabled plugin")
	}
}

func TestEnteringSafeModeStopsRunningPlugins(t *testing.T) {
	host, exited := newRunningHost(t)

	host.Management.Teardown.SetSafeMode(true)

	waitForProcessExit(t, exited)
	if state := supervisorOf(host.Management, "org.example.sample").GetState(); state != lifecycle.StateDormant {
		t.Fatalf("expected StateDormant, got %v", state)
	}
}

// ResolveCapability reports why no plugin responds: none declares the
// capability, or those that do are disabled or turned off by safe mode.
func TestResolveCapabilityReturnsWhyNoPluginAnswers(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	for _, id := range []string{"md.numen.b", "md.numen.a"} {
		setPlugin(host.Management, id, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id, Capabilities: []string{"org.example.widget"}}})
	}
	getReason := func(capability string) plugindomain.UnavailableReason {
		t.Helper()
		_, err := host.Management.Registry.ResolveCapability(capability)
		var missing *plugindomain.UnavailableError
		if !errors.As(err, &missing) || !errors.Is(err, domain.ErrUnavailable) || missing.Capability != capability {
			t.Fatalf("ResolveCapability(%q) = %v, want an UnavailableError for it", capability, err)
		}
		return missing.Reason
	}

	if found, err := host.Management.Registry.ResolveCapability("org.example.widget"); err != nil || found.Manifest.ID != "md.numen.a" {
		t.Fatalf("ResolveCapability = %q, %v, want the lowest id", found.Manifest.ID, err)
	}
	if got := getReason("org.example.gadget"); got != plugindomain.NotInstalled {
		t.Errorf("a capability nothing declares is %v, want not installed", got)
	}
	if err := setEnabled(t.Context(), host, "md.numen.a", false); err != nil {
		t.Fatal(err)
	}
	if found, err := host.Management.Registry.ResolveCapability("org.example.widget"); err != nil || found.Manifest.ID != "md.numen.b" {
		t.Fatalf("ResolveCapability = %q, %v, want the enabled one", found.Manifest.ID, err)
	}
	if err := setEnabled(t.Context(), host, "md.numen.b", false); err != nil {
		t.Fatal(err)
	}
	if got := getReason("org.example.widget"); got != plugindomain.Disabled {
		t.Errorf("a capability every declaring plugin of is disabled is %v, want disabled", got)
	}
	for _, id := range []string{"md.numen.a", "md.numen.b"} {
		if err := setEnabled(t.Context(), host, id, true); err != nil {
			t.Fatal(err)
		}
	}
	host.Management.Teardown.SetSafeMode(true)
	if got := getReason("org.example.widget"); got != plugindomain.Disabled {
		t.Errorf("a capability in safe mode is %v, want disabled", got)
	}
	if _, ok := host.Management.Registry.FindPluginByCapability("org.example.widget"); ok {
		t.Error("FindPluginByCapability found a plugin ResolveCapability does not")
	}
}

// A plugin EnsureActive cannot start is distinguished from one that is absent
// or turned off.
func TestEnsureActiveReturnsWhyAPluginIsUnavailable(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	setPlugin(host.Management, "md.numen.a", manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: "md.numen.a"}})
	if err := setEnabled(t.Context(), host, "md.numen.a", false); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]plugindomain.UnavailableReason{
		"md.numen.absent": plugindomain.NotInstalled,
		"md.numen.a":      plugindomain.Disabled,
	} {
		_, err := host.Management.Activation.EnsureActive(t.Context(), id, getTestHolder())
		var missing *plugindomain.UnavailableError
		if !errors.As(err, &missing) || missing.Reason != want || missing.PluginID != id {
			t.Errorf("EnsureActive(%q) = %v, want reason %v", id, err, want)
		}
	}
}

func TestTriggerEventContinuesPastAFailingPlugin(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	for _, id := range []string{"a.failing", "b.working"} {
		setPlugin(host.Management, id, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{
			ID: id, ActivationEvents: []manifest.ActivationEvent{{Event: manifest.ActivationEventIndexChanged}}, Backend: manifest.Backend{Entrypoint: "bin/plugin"},
		}})
	}
	var started atomic.Int32
	working := startSleepLauncher(t, &started, nil)
	host.Supervision.Processes.SetLauncher(func(ctx context.Context, p manifest.DiscoveredPlugin, portNumber int, token string) (*os.Process, io.ReadCloser, error) {
		if p.Manifest.ID == "a.failing" {
			return nil, nil, errors.New("exec format error")
		}
		return working(ctx, p, portNumber, token)
	})

	activated, err := host.Management.Events.TriggerEvent(t.Context(), manifest.ActivationEventIndexChanged)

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

func TestAFailedEvictionIsReportedAndNotCountedAsEvicted(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	var reported []error
	host.Supervision.Failures.SetErrorHandler(func(err error) { reported = append(reported, err) })
	cmd := wiretest.NewIdleCommand(t.Context())
	if err := cmd.Start(); err != nil {
		t.Fatalf("start process: %v", err)
	}
	t.Cleanup(func() { wiretest.KillProcess(t, cmd.Process) })
	sup := lifecycle.New(nil)
	group, err := lifecycle.NewGroup(cmd.Process)
	if err != nil {
		t.Fatal(err)
	}
	if err := sup.Attach(t.Context(), group, testsupport.GetMachine().Now()); err != nil {
		t.Fatalf("attach: %v", err)
	}
	release := make(chan struct{})
	teardownResult := make(chan error, 1)
	t.Cleanup(func() {
		close(release)
		if err := <-teardownResult; err != nil {
			t.Error(err)
		}
	})
	go func() {
		teardownResult <- sup.Teardown(context.WithoutCancel(t.Context()), 100*time.Millisecond, func(context.Context) error {
			<-release
			return nil
		})
	}()
	testsupport.WaitFor(t, func() bool { return sup.GetState() == lifecycle.StateDeactivating })
	canceled, cancel := context.WithCancel(t.Context())
	cancel()

	targets := []supervision.Target{{ID: "p", PID: cmd.Process.Pid, Sup: sup, Endpoint: supervision.CreateNoEndpoint()}}
	evicted := plugin.GetStopper(host.Management.Teardown).EvictTargets(canceled, targets, time.Millisecond)

	if len(evicted) != 0 {
		t.Fatalf("a failed eviction was counted: %v", evicted)
	}
	if len(reported) != 1 {
		t.Fatalf("expected one reported error, got %v", reported)
	}
}

// startedChild is a child process a plugin started: its pid and the port it listens on.
type startedChild struct {
	pid  int
	port int
}

func readStartedChild(t *testing.T, file string) startedChild {
	t.Helper()
	var child startedChild
	wiretest.WaitUntil(t, "the plugin to start its child process", func() bool {
		data, err := os.ReadFile(file)
		if err != nil {
			return false
		}
		pid, port, _ := strings.Cut(string(data), " ")
		var pidErr, portErr error
		child.pid, pidErr = strconv.Atoi(pid)
		child.port, portErr = strconv.Atoi(port)
		return pidErr == nil && portErr == nil
	})
	t.Cleanup(func() {
		if proc, err := os.FindProcess(child.pid); err == nil {
			wiretest.KillProcess(t, proc)
			waitForExit(t, proc)
		}
	})
	return child
}

func isListening(ctx context.Context, port int) bool {
	dialer := net.Dialer{Timeout: 200 * time.Millisecond}
	conn, err := dialer.DialContext(ctx, "tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return false
	}
	return conn.Close() == nil
}

func TestStopKillsTheChildrenOfAPlugin(t *testing.T) {
	host, binary := newHostOfAPluginWritingToStderr(t)
	childFile := filepath.Join(t.TempDir(), "child")
	writeHook(t, binary, childFileHook, childFile)
	if _, err := host.Management.Activation.EnsureActive(t.Context(), "org.example.sample", getTestHolder()); err != nil {
		t.Fatalf("EnsureActive: %v", err)
	}
	child := readStartedChild(t, childFile)
	if !isListening(t.Context(), child.port) {
		t.Fatalf("the child process %d of the plugin does not listen on %d", child.pid, child.port)
	}

	if err := host.Management.Teardown.StopPlugin(t.Context(), "org.example.sample"); err != nil {
		t.Fatalf("StopPlugin: %v", err)
	}

	wiretest.WaitUntil(t, "the child process of the stopped plugin to end", func() bool { return !isListening(t.Context(), child.port) })
}
