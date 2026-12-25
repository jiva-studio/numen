package plugin

import (
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/bridge"
)

type (
	fileTypes interface {
		IsTakingFile(pluginID, path string, noteTypes []domain.NoteType) bool
	}
	capabilityLookup interface {
		HasCapability(pluginID, capability string) bool
	}
)

// CallerManifests tells the host endpoint what the manifest of a calling plugin declares: the files it takes and
// whether it is a vault provider.
type CallerManifests struct {
	files        fileTypes
	capabilities capabilityLookup
}

// NewCallerManifests answers IsTakingFile from the content types and IsVaultProvider from the registry.
func NewCallerManifests(types *ContentTypes, registry *Registry) CallerManifests {
	return CallerManifests{files: types, capabilities: registry}
}

// IsTakingFile reports whether the plugin takes the file at the path, as ContentTypes.IsTakingFile does.
func (m CallerManifests) IsTakingFile(pluginID, path string, noteTypes []domain.NoteType) bool {
	return m.files.IsTakingFile(pluginID, path, noteTypes)
}

// IsVaultProvider reports whether the manifest of the plugin declares the capability vault.provider.
func (m CallerManifests) IsVaultProvider(pluginID string) bool {
	return m.capabilities.HasCapability(pluginID, bridge.CapabilityVaultProvider)
}

// IsCollectionProvider reports whether the plugin declares search.collection.
func (m CallerManifests) IsCollectionProvider(pluginID string) bool {
	return m.capabilities.HasCapability(pluginID, bridge.CapabilitySearchCollection)
}
