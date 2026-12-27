package plugin_test

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/lifecycle"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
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
