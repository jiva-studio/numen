package plugin

import (
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// Lookups are the lookups of the plugins that a Registry gives.
type Lookups interface {
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
	ResolveService(service string) (manifest.DiscoveredPlugin, bool)
	ResolveCapability(capability string) (manifest.DiscoveredPlugin, error)
	ResolveNoteProfile(noteType domain.NoteType) (domain.NoteProfile, bool)
}

// ServingLookups are the lookups of the plugins with the answer whether a call to a plugin starts its process.
type ServingLookups struct {
	Lookups
	requires *Requirements
}

// NewServingLookups creates the lookups that judge the backend of a plugin by the requirements.
func NewServingLookups(lookups Lookups, requires *Requirements) ServingLookups {
	return ServingLookups{Lookups: lookups, requires: requires}
}

// CanServe reports whether the plugin is installed and enabled and holds every condition of the host that its backend
// requires, so that a call to it starts its process. It starts nothing.
func (s ServingLookups) CanServe(pluginID string) bool {
	p, ok := s.GetPlugin(pluginID)
	return ok && s.requires.GetUnmet(p.Manifest.Backend, activationCall) == ""
}
