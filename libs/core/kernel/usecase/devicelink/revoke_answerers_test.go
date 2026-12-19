package devicelink_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/usecase/devicelink"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

type pluginList struct {
	plugins  []manifest.DiscoveredPlugin
	disabled map[string]bool
}

func (l pluginList) ListPlugins() []manifest.DiscoveredPlugin { return l.plugins }

func (l pluginList) IsPluginEnabled(pluginID string) bool { return !l.disabled[pluginID] }

func getPlugin(id string, permissions ...string) manifest.DiscoveredPlugin {
	return manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id, Permissions: permissions}}
}

func TestRevokeAnswerersAreTheEnabledPluginsWithThePermissionIdentityRevoke(t *testing.T) {
	t.Parallel()
	list := pluginList{plugins: []manifest.DiscoveredPlugin{
		getPlugin("md.numen.account", manifest.PermissionIdentity, manifest.PermissionIdentityLink),
		getPlugin("md.numen.tools.shares", manifest.PermissionIdentity, manifest.PermissionIdentityRevoke),
		getPlugin("md.numen.tools.sync", manifest.PermissionIdentity, manifest.PermissionIdentityRevoke),
	}}
	if got := devicelink.NewRevokeAnswerers(list).ListRevokeAnswerers(); !slices.Equal(got, []string{"md.numen.tools.shares", "md.numen.tools.sync"}) {
		t.Fatalf("ListRevokeAnswerers() = %v, want the two plugins that keep logs, in the order of their ids", got)
	}

	list.disabled = map[string]bool{"md.numen.tools.sync": true}

	if got := devicelink.NewRevokeAnswerers(list).ListRevokeAnswerers(); !slices.Equal(got, []string{"md.numen.tools.shares"}) {
		t.Errorf("ListRevokeAnswerers() = %v, want the disabled plugin left out", got)
	}
}
