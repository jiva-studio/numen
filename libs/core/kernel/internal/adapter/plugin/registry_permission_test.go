package plugin_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/revokeanswerers"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
)

func TestListRevokeAnswerersNamesTheEnabledPluginsWithThePermissionIdentityRevoke(t *testing.T) {
	host := pluginhost.New(t, testsupport.GetMachine(), "desktop.notes")
	keeps := manifest.Permissions{manifest.PermissionIdentity, manifest.PermissionIdentityRevoke}
	for id, permissions := range map[string]manifest.Permissions{
		"md.numen.tools.sync":   keeps,
		"md.numen.tools.shares": keeps,
		"md.numen.account":      {manifest.PermissionIdentity, manifest.PermissionIdentityLink},
	} {
		setPlugin(host.Management, id, manifest.DiscoveredPlugin{Manifest: manifest.Manifest{ID: id, Permissions: permissions}})
	}
	if got := revokeanswerers.New(host.Management.Registry).ListRevokeAnswerers(); !slices.Equal(got, []string{"md.numen.tools.shares", "md.numen.tools.sync"}) {
		t.Fatalf("ListRevokeAnswerers() = %v, want the two plugins that keep logs, in the order of their ids", got)
	}

	if err := setEnabled(t.Context(), host, "md.numen.tools.sync", false); err != nil {
		t.Fatal(err)
	}

	if got := revokeanswerers.New(host.Management.Registry).ListRevokeAnswerers(); !slices.Equal(got, []string{"md.numen.tools.shares"}) {
		t.Errorf("ListRevokeAnswerers() = %v, want the disabled plugin left out", got)
	}
}
