package plugin_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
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

	for range 100 {
		if found, err := host.Management.Registry.ResolveCapability("org.example.widget"); err != nil || found.Manifest.ID != "md.numen.a" {
			t.Fatalf("ResolveCapability = %q, %v, want the lowest id at every lookup", found.Manifest.ID, err)
		}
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
