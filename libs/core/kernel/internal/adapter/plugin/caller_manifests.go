package plugin

import "github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"

// CallerManifests tells the host endpoint what the manifest of a calling plugin declares: the files it takes and
// whether it is a vault provider.
type CallerManifests struct {
	*ContentTypes
	registry *Registry
}

// NewCallerManifests creates the answers over the content types and the registry of the plugins.
func NewCallerManifests(types *ContentTypes, registry *Registry) CallerManifests {
	return CallerManifests{ContentTypes: types, registry: registry}
}

// IsVaultProvider reports whether the manifest of the plugin declares the capability vault.provider.
func (m CallerManifests) IsVaultProvider(pluginID string) bool {
	return m.registry.HasCapability(pluginID, bridge.CapabilityVaultProvider)
}
