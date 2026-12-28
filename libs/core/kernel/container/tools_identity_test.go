package container_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/identityfile"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/identity"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
)

// A plugin may list its tools by the identity of the device, and the host keeps a listing after the plugin stops, so
// an identity that is created or removed has the plugin asked again.
func TestTheToolsAreListedAgainAfterTheIdentityOfTheDeviceChanges(t *testing.T) {
	t.Parallel()
	res := container.NewResources()
	container.SetKeys(res, deviceKeys{})
	res.Stores.Chains = identityfile.Open(t.TempDir())
	plugin := &toolPlugin{tools: []*v1.PluginTool{newPluginTool("before_identity", v1.ToolEffect_TOOL_EFFECT_READ_ONLY)}}
	plugins := []testPlugin{toolsAt(vaultPlugin, []string{"vault:read"}, plugin), newCaller("vault:read")}
	host := serveOn(t, plugins, func(dir string) *pluginhost.Host {
		management, supervision, err := container.OpenPluginRoles(res, container.PluginHostRequest{
			Target: "desktop.notes", Dirs: []string{dir}, Report: func(error) {}, Clock: testsupport.GetMachine(),
			OnAccount: func(follow func(context.Context)) { follow(t.Context()) },
		})
		if err != nil {
			t.Fatal(err)
		}
		supervision.Storage.SetStorageRoots(t.TempDir(), "")
		return &pluginhost.Host{Management: management, Supervision: supervision}
	})
	client := openToolsOfHost(t, host)
	listToolsOfHost(t, client)
	identities := identity.NewDeps(res.Stores.Keys, deviceKeys{}, testsupport.GetMachine(), testsupport.GetMachineEntropy()).
		WithProgress(container.GetIdentityProgress(res)).WithChains(res.Stores.Chains)

	plugin.setTools(newPluginTool("with_identity", v1.ToolEffect_TOOL_EFFECT_READ_ONLY))
	if _, err := identity.NewCreateIdentityOfNewWords(identities).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if names := getToolNames(listToolsOfHost(t, client)); !slices.Equal(names, []string{"with_identity"}) {
		t.Errorf("after the identity was created the host lists %v, want with_identity", names)
	}

	plugin.setTools(newPluginTool("identity_removed", v1.ToolEffect_TOOL_EFFECT_READ_ONLY))
	if err := identity.NewDeleteIdentity(identities).Execute(t.Context()); err != nil {
		t.Fatal(err)
	}

	if names := getToolNames(listToolsOfHost(t, client)); !slices.Equal(names, []string{"identity_removed"}) {
		t.Errorf("after the identity was removed the host lists %v, want identity_removed", names)
	}
}

// deviceKeys is a key store in memory.
type deviceKeys map[string]string

func (k deviceKeys) GetKey(_ context.Context, name string) (string, error) {
	if value, ok := k[name]; ok {
		return value, nil
	}
	return "", plugindomain.ErrNoKey
}

func (k deviceKeys) SetKey(_ context.Context, name, value string) error { k[name] = value; return nil }

func (k deviceKeys) DeleteKey(_ context.Context, name string) error {
	if _, ok := k[name]; !ok {
		return plugindomain.ErrNoKey
	}
	delete(k, name)
	return nil
}

// GetInstanceName names the device the identity is made on.
func (deviceKeys) GetInstanceName() string { return "orchard" }
