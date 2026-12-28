package container

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
)

// The capabilities a manifest may declare are those the adapters of the core resolve a plugin by.
func TestTheCapabilitiesAManifestMayDeclareAreTheOnesTheHostResolves(t *testing.T) {
	t.Parallel()
	want := []string{
		bridge.CapabilityFilesProvider, bridge.CapabilitySearchCollection, bridge.CapabilitySearchSource,
		bridge.CapabilityStoreCleanup, bridge.CapabilityStoreOwner, bridge.CapabilityTools, bridge.CapabilityVaultProvider,
	}
	got := slices.Sorted(slices.Values(manifest.ListPluginCapabilities()))
	if !slices.Equal(got, want) {
		t.Errorf("PluginCapabilities = %v, want %v", got, want)
	}
}
