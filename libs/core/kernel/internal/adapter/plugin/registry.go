package plugin

import (
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/supervision"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/contenttypes"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

var (
	errPluginNotFound = errors.New("plugin not found")
	// ErrSafeModeActive is what a call fails with while the host runs in safe mode.
	ErrSafeModeActive = errors.New("plugin host is running in safe mode")
	errHostClosed     = errors.New("plugin host is shut down")
)

// Registry answers which plugins the host knows and which of them are enabled. In safe mode it
// knows none.
type Registry struct {
	set      *PluginSet
	mode     safeModeReader
	sups     *supervision.Supervisors
	readers  *contenttypes.Lookup
	getTools func(pluginID string) []plugindomain.ContributionItem
	requires *Requirements
}

// safeModeReader reports whether the host runs in safe mode.
type safeModeReader interface {
	IsSafeMode() bool
}

// RegistryDeps are what a Registry answers from.
type RegistryDeps struct {
	Set          *PluginSet
	Mode         safeModeReader
	Supervisors  *supervision.Supervisors
	Readers      *contenttypes.Lookup
	GetTools     func(pluginID string) []plugindomain.ContributionItem
	Requirements *Requirements
}

// NewRegistry creates the registry over the set of plugins.
func NewRegistry(d RegistryDeps) *Registry {
	return &Registry{set: d.Set, mode: d.Mode, sups: d.Supervisors, readers: d.Readers, getTools: d.GetTools, requires: d.Requirements}
}

// ListPlugins returns all discovered plugins registered with the host, in the order of their ids.
func (r *Registry) ListPlugins() []manifest.DiscoveredPlugin {
	v, release := r.set.getView()
	defer release()
	if r.mode.IsSafeMode() {
		return nil
	}
	return v.ordered()
}

// GetPlugin retrieves a single enabled plugin by its unique identifier.
func (r *Registry) GetPlugin(id string) (manifest.DiscoveredPlugin, bool) {
	v, release := r.set.getView()
	defer release()
	if r.mode.IsSafeMode() {
		return manifest.DiscoveredPlugin{}, false
	}
	p, ok := v.get(id)
	if !ok || !v.isEnabled(id) {
		return manifest.DiscoveredPlugin{}, false
	}
	return p, true
}

// FindModelDependency returns the model that the manifest of an enabled plugin declares under id.
func (r *Registry) FindModelDependency(pluginID, id string) (manifest.DependencyRequirement, bool) {
	p, ok := r.GetPlugin(pluginID)
	if !ok {
		return manifest.DependencyRequirement{}, false
	}
	return p.Manifest.Dependencies.FindModel(id)
}

// IsPluginEnabled reports whether the settings of the plugin leave it enabled.
func (r *Registry) IsPluginEnabled(pluginID string) bool {
	v, release := r.set.getView()
	defer release()
	return v.isEnabled(pluginID)
}

// ResolveCapability finds the enabled plugin with the lowest id among those declaring the given
// capability. Where none is enabled, the error is a *plugin.UnavailableError: Disabled when a
// plugin declares it and it is switched off or the host is in safe mode, NotInstalled when
// none declares it.
func (r *Registry) ResolveCapability(capability string) (manifest.DiscoveredPlugin, error) {
	v, release := r.set.getView()
	defer release()

	isSafe := r.mode.IsSafeMode()
	reason := plugindomain.NotInstalled
	for _, p := range v.ordered() {
		if !p.Manifest.Capabilities.Has(capability) {
			continue
		}
		if isSafe || !v.isEnabled(p.Manifest.ID) {
			reason = plugindomain.Disabled
			continue
		}
		return p, nil
	}
	missing := &plugindomain.UnavailableError{Capability: capability, Reason: reason}
	if isSafe {
		missing.Err = ErrSafeModeActive
	}
	return manifest.DiscoveredPlugin{}, missing
}

// ResolveService finds the enabled plugin with the lowest id among those that serve the service to
// the windows.
func (r *Registry) ResolveService(service string) (manifest.DiscoveredPlugin, bool) {
	v, release := r.set.getView()
	defer release()
	for _, p := range v.enabled() {
		if p.Manifest.Services.Has(service) {
			return p, true
		}
	}
	return manifest.DiscoveredPlugin{}, false
}

// ResolveNoteProfile returns how the index stores the notes of a type, as
// defined by the enabled plugin with the lowest id among those declaring the
// type.
func (r *Registry) ResolveNoteProfile(noteType domain.NoteType) (domain.NoteProfile, bool) {
	v, release := r.set.getView()
	defer release()
	for _, p := range v.enabled() {
		if declared, found := p.Manifest.Contributes.NoteTypes.Get(string(noteType)); found {
			return declared.GetProfile(), true
		}
	}
	return domain.NoteProfile{}, false
}

func (r *Registry) FindPluginByCapability(capability string) (manifest.DiscoveredPlugin, bool) {
	p, err := r.ResolveCapability(capability)
	return p, err == nil
}

// GetPluginSettingDeclarations returns the settings the manifest of the plugin declares, and false
// for a plugin the host does not know.
func (r *Registry) GetPluginSettingDeclarations(pluginID string) ([]manifest.Setting, bool) {
	p, ok := r.set.getKnownPlugin(pluginID)
	if !ok {
		return nil, false
	}
	return slices.Clone(p.Manifest.Settings), true
}

// IsEnabled reports whether the host knows the plugin and has it enabled. In safe mode it has none.
func (r *Registry) IsEnabled(pluginID string) bool {
	_, ok := r.GetPlugin(pluginID)
	return ok
}

// CanServe reports whether the plugin is installed and enabled and holds every condition of the host that its backend
// requires, so that a call to it starts its process. It starts nothing.
func (r *Registry) CanServe(pluginID string) bool {
	p, ok := r.GetPlugin(pluginID)
	return ok && r.requires.GetUnmet(p.Manifest.Backend) == ""
}
