package plugin

// ServingRegistry is a registry that also tells whether a call to a plugin starts its process.
type ServingRegistry struct {
	*Registry
	requires *Requirements
}

// NewServingRegistry creates the registry that judges the backend of a plugin by the requirements.
func NewServingRegistry(registry *Registry, requires *Requirements) ServingRegistry {
	return ServingRegistry{Registry: registry, requires: requires}
}

// CanServe reports whether the plugin is installed and enabled and holds every condition of the host that its backend
// requires, so that a call to it starts its process. It starts nothing.
func (s ServingRegistry) CanServe(pluginID string) bool {
	p, ok := s.GetPlugin(pluginID)
	return ok && s.requires.GetUnmet(p.Manifest.Backend) == ""
}
