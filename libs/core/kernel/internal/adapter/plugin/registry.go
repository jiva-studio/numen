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
}

// safeModeReader reports whether the host runs in safe mode.
type safeModeReader interface {
	IsSafeMode() bool
}

// RegistryDeps are what a Registry answers from.
type RegistryDeps struct {
	Set         *PluginSet
	Mode        safeModeReader
	Supervisors *supervision.Supervisors
	Readers     *contenttypes.Lookup
	GetTools    func(pluginID string) []plugindomain.ContributionItem
}

// NewRegistry creates the registry over the set of plugins.
func NewRegistry(d RegistryDeps) *Registry {
	return &Registry{set: d.Set, mode: d.Mode, sups: d.Supervisors, readers: d.Readers, getTools: d.GetTools}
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
		missing.Err = plugindomain.ErrSafeMode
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

// HasCapability reports whether the manifest of the plugin declares the capability. It is false for a plugin the host
// does not know.
func (r *Registry) HasCapability(pluginID, capability string) bool {
	p, ok := r.set.getKnownPlugin(pluginID)
	return ok && p.Manifest.Capabilities.Has(capability)
}

// IsEnabled reports whether the host knows the plugin and has it enabled. In safe mode it has none.
func (r *Registry) IsEnabled(pluginID string) bool {
	_, ok := r.GetPlugin(pluginID)
	return ok
}

// ListRevokeAnswerers returns the ids of the enabled plugins with the permission identity:revoke, in the order of their ids: a
// pending revoke waits for their answers. In safe mode it returns none.
func (r *Registry) ListRevokeAnswerers() []string {
	return r.listEnabledWithPermission(manifest.PermissionIdentityRevoke)
}

func (r *Registry) listEnabledWithPermission(permission string) []string {
	v, release := r.set.getView()
	defer release()
	var ids []string
	for _, p := range v.enabled() {
		if p.Manifest.Permissions.Has(permission) {
			ids = append(ids, p.Manifest.ID)
		}
	}
	return ids
}
