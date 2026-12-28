package providerbridge

import (
	"github.com/jiva-studio/numen/libs/core/kernel/domain/connection"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// ConnectionPlugins provides the plugins and their manifests. GetPlugin answers only for an enabled plugin.
type ConnectionPlugins interface {
	ListPlugins() []manifest.DiscoveredPlugin
	GetPlugin(id string) (manifest.DiscoveredPlugin, bool)
}

// CodeVersions names the version of the code each plugin runs.
type CodeVersions interface {
	GetCodeVersion(pluginID string) string
}

// ConnectionTypes lists the kinds of connection the manifests of the enabled plugins declare. It answers
// from the discovered manifests and starts no plugin process.
type ConnectionTypes struct {
	host     ConnectionPlugins
	versions CodeVersions
}

// NewConnectionTypes returns the list over the plugins the host registers. A type carries the version of the code of
// its plugin from versions, so an answer kept for an older build of the plugin is not taken for this one.
func NewConnectionTypes(plugins ConnectionPlugins, versions CodeVersions) *ConnectionTypes {
	return &ConnectionTypes{host: plugins, versions: versions}
}

// ListTypes returns the types of the enabled plugins, in the order of the plugin ids and then of
// the manifest.
func (r *ConnectionTypes) ListTypes() []connection.Type {
	var types []connection.Type
	for _, discovered := range r.host.ListPlugins() {
		plugin, isEnabled := r.host.GetPlugin(discovered.Manifest.ID)
		if !isEnabled {
			continue
		}
		for _, declared := range plugin.Manifest.Contributes.ConnectionTypes {
			types = append(types, connection.Type{
				PluginID: plugin.Manifest.ID, PluginName: plugin.Manifest.Name, PluginVersion: r.versions.GetCodeVersion(plugin.Manifest.ID),
				IsAvailable: true, Declaration: declared, EnglishTexts: plugin.EnglishTexts,
			})
		}
	}
	return types
}

// ListOperationTitles returns the titles the enabled plugins give operations, one for each name: the
// first declaration in the order of the plugin ids.
func (r *ConnectionTypes) ListOperationTitles() []manifest.Operation {
	var titles []manifest.Operation
	named := map[string]bool{}
	for _, discovered := range r.host.ListPlugins() {
		plugin, isEnabled := r.host.GetPlugin(discovered.Manifest.ID)
		if !isEnabled {
			continue
		}
		for _, declared := range plugin.Manifest.Contributes.Operations {
			if !named[declared.Name] {
				named[declared.Name] = true
				titles = append(titles, declared)
			}
		}
	}
	return titles
}

// GetEnglishOperationTitle returns the English title ListOperationTitles has for the operation, and its name where no
// enabled plugin titles it.
func (r *ConnectionTypes) GetEnglishOperationTitle(operation string) string {
	for _, discovered := range r.host.ListPlugins() {
		plugin, isEnabled := r.host.GetPlugin(discovered.Manifest.ID)
		if !isEnabled {
			continue
		}
		for _, declared := range plugin.Manifest.Contributes.Operations {
			if declared.Name == operation {
				return plugin.EnglishTexts.GetText(declared.Title)
			}
		}
	}
	return operation
}

// GetType returns the type with the id, and false where no enabled plugin declares it.
func (r *ConnectionTypes) GetType(typeID string) (connection.Type, bool) {
	pluginID, localID, isValid := manifest.SplitConnectionTypeID(typeID)
	if !isValid {
		return connection.Type{}, false
	}
	plugin, isEnabled := r.host.GetPlugin(pluginID)
	if !isEnabled {
		return connection.Type{}, false
	}
	declared, isDeclared := plugin.Manifest.Contributes.ConnectionTypes.Get(localID)
	if !isDeclared {
		return connection.Type{}, false
	}
	return connection.Type{
		PluginID: plugin.Manifest.ID, PluginName: plugin.Manifest.Name, PluginVersion: r.versions.GetCodeVersion(plugin.Manifest.ID),
		IsAvailable: true, Declaration: declared, EnglishTexts: plugin.EnglishTexts,
	}, true
}
