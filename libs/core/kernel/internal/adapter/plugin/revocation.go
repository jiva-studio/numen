package plugin

import (
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

// RevocationList answers which versions of plugins the public plugin registry revokes. A revoked
// version is treated as disabled whatever its settings say: it is not started and provides nothing.
type RevocationList interface {
	// FindRevocation returns the reason the registry gives for revoking the plugin at the version,
	// and whether it revokes it.
	FindRevocation(pluginID, version string) (string, bool)
}

func (v setView) isRevoked(p manifest.DiscoveredPlugin) bool {
	if v.set.revocations == nil {
		return false
	}
	list := v.set.revocations.Get()
	if list == nil {
		return false
	}
	_, isRevoked := list.FindRevocation(p.Manifest.ID, p.Manifest.Version)
	return isRevoked
}

// ListRevokedPlugins returns the ids of the plugins the host knows whose version the registry revokes,
// in the order of their ids.
func (r *Registry) ListRevokedPlugins() []string {
	v, release := r.set.getView()
	defer release()
	var ids []string
	for _, p := range v.ordered() {
		if v.isRevoked(p) {
			ids = append(ids, p.Manifest.ID)
		}
	}
	return ids
}
