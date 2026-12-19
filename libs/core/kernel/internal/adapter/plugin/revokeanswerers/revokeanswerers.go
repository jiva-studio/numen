// Package revokeanswerers names the plugins a pending revoke of a device waits for.
package revokeanswerers

import "github.com/jiva-studio/numen/libs/plugin/catalog/manifest"

// Plugins is what the host knows of its plugins: those it knows, none in safe mode, and whether each is enabled.
type Plugins interface {
	ListPlugins() []manifest.DiscoveredPlugin
	IsPluginEnabled(pluginID string) bool
}

// Answerers reads the plugins a pending revoke waits for from the plugins of the host.
type Answerers struct {
	plugins Plugins
}

// New returns the answerers over the plugins of the host.
func New(plugins Plugins) Answerers { return Answerers{plugins: plugins} }

// ListRevokeAnswerers returns the ids of the enabled plugins with the permission identity:revoke, in the order of their ids: a
// pending revoke waits for their answers. In safe mode it returns none.
func (a Answerers) ListRevokeAnswerers() []string {
	var ids []string
	for _, p := range a.plugins.ListPlugins() {
		if p.Manifest.Permissions.Has(manifest.PermissionIdentityRevoke) && a.plugins.IsPluginEnabled(p.Manifest.ID) {
			ids = append(ids, p.Manifest.ID)
		}
	}
	return ids
}
