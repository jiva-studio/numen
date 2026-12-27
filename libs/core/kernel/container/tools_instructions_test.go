package container_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport/pluginhost"

	"connectrpc.com/connect"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"
	"github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1/numenv1connect"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint"
	vaultapi "github.com/jiva-studio/numen/libs/core/kernel/adapter/plugin/hostendpoint/vault"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

const (
	atlasPlugin  = "md.test.atlas"
	zitherPlugin = "md.test.zither"

	atlasOpenSentence   = "Open the atlas with atlas_open before you name a country."
	atlasFindSentence   = "Find a map with atlas_find by its title."
	atlasSharedSentence = "Close the atlas with atlas_close or atlas_find when the reading ends."
	zitherTuneSentence  = "Tune the zither with zither_tune, one string at a time."
)

// toolPluginFixture is a plugin that lists the tools it is given, or fails to list when it is given
// an error.
type toolPluginFixture struct {
	numenv1connect.UnimplementedPluginToolServiceHandler
	tools []*v1.PluginTool
	err   error
}

func (p *toolPluginFixture) ListTools(
	context.Context, *connect.Request[v1.ListToolsRequest],
) (*connect.Response[v1.ListToolsResponse], error) {
	if p.err != nil {
		return nil, connect.NewError(connect.CodeInternal, p.err)
	}
	return connect.NewResponse(&v1.ListToolsResponse{Tools: p.tools}), nil
}

func getInstructionsAt(id string, permissions []string, served *toolPluginFixture) testPlugin {
	return testPlugin{
		id: id, capabilities: []string{"tools"}, permissions: permissions,
		mount: func(mux *http.ServeMux) { mux.Handle(numenv1connect.NewPluginToolServiceHandler(served)) },
	}
}

func newToolWithInstructions(name string, effect v1.ToolEffect, sentences []string) *v1.PluginTool {
	tool := newPluginTool(name, effect)
	tool.Instructions = sentences
	return tool
}

func newToolsPlugin(tools ...*v1.PluginTool) *toolPluginFixture {
	return &toolPluginFixture{tools: tools}
}

func newReadOnlyTool(name string, sentences ...string) *v1.PluginTool {
	return newToolWithInstructions(name, v1.ToolEffect_TOOL_EFFECT_READ_ONLY, sentences)
}

func newMCPCaller() testPlugin {
	return newCaller("vault:read")
}

func openToolsOfHost(t *testing.T, host *pluginhost.Host) numenv1connect.PluginToolServiceClient {
	t.Helper()
	t.Cleanup(func() {
		if err := host.Management.Teardown.TeardownAll(context.WithoutCancel(t.Context()), time.Millisecond); err != nil {
			t.Error(err)
		}
	})
	access := &vaultapi.Access{Switch: shownVault{
		vault: domain.Vault{ID: "v-orchard", Name: "Orchard"}, other: domain.Vault{ID: "v-garden", Name: "Garden"},
	}}
	container.UpdateLent(container.AdaptTestPlugins(host.Management, host.Supervision), func(l *hostendpoint.Lent) { l.Vault = access })
	port, err := host.Supervision.Services.OpenHostEndpoint(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	caller, err := host.Management.Activation.EnsureActive(t.Context(), mcpPlugin, plugindomain.Holder{Who: plugindomain.WhoWindow})
	if err != nil {
		t.Fatal(err)
	}
	return numenv1connect.NewPluginToolServiceClient(
		&http.Client{Transport: bearerTransport{token: caller.Token}}, fmt.Sprintf("http://127.0.0.1:%d", port))
}

func listToolsOfHost(t *testing.T, client numenv1connect.PluginToolServiceClient) *v1.ListToolsResponse {
	t.Helper()
	listing, err := client.ListTools(t.Context(), connect.NewRequest(&v1.ListToolsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	return listing.Msg
}

func getToolNames(listing *v1.ListToolsResponse) []string {
	names := make([]string, 0, len(listing.GetTools()))
	for _, one := range listing.GetTools() {
		names = append(names, one.GetName())
	}
	return names
}

func getSentencesByTool(listing *v1.ListToolsResponse) map[string][]string {
	byTool := map[string][]string{}
	for _, one := range listing.GetTools() {
		byTool[one.GetName()] = one.GetInstructions()
	}
	return byTool
}

func TestTheHostListsEachToolWithItsOwnSentencesInPluginIdOrder(t *testing.T) {
	t.Parallel()
	host := hostOver(t,
		getInstructionsAt(zitherPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("zither_tune", zitherTuneSentence))),
		getInstructionsAt(atlasPlugin, []string{"vault:read"}, newToolsPlugin(
			newReadOnlyTool("atlas_open", atlasOpenSentence),
			newReadOnlyTool("atlas_find", atlasFindSentence, atlasSharedSentence),
			newReadOnlyTool("atlas_close", atlasSharedSentence),
		)),
		newMCPCaller(),
	)

	listing := listToolsOfHost(t, openToolsOfHost(t, host))

	if names := getToolNames(listing); !slices.Equal(names, []string{"atlas_open", "atlas_find", "atlas_close", "zither_tune"}) {
		t.Fatalf("the host lists the tools %v", names)
	}
	want := map[string][]string{
		"atlas_open":  {atlasOpenSentence},
		"atlas_find":  {atlasFindSentence, atlasSharedSentence},
		"atlas_close": {atlasSharedSentence},
		"zither_tune": {zitherTuneSentence},
	}
	for name, sentences := range getSentencesByTool(listing) {
		if !slices.Equal(sentences, want[name]) {
			t.Errorf("the host lists %s with the sentences %q, want %q", name, sentences, want[name])
		}
	}
}

// The caller has vault:read only, so a read-write tool and its sentence are not listed to it.
func TestListedToolsHaveNoSentenceOfAnOmittedTool(t *testing.T) {
	t.Parallel()
	burnSentence := "Burn the old maps with atlas_burn after you copy them."
	host := hostOver(t,
		getInstructionsAt(atlasPlugin, []string{"vault:read", "vault:write"}, newToolsPlugin(
			newReadOnlyTool("atlas_open", atlasOpenSentence),
			newToolWithInstructions("atlas_burn", v1.ToolEffect_TOOL_EFFECT_READ_WRITE, []string{burnSentence}),
		)),
		newMCPCaller(),
	)

	listing := listToolsOfHost(t, openToolsOfHost(t, host))

	if names := getToolNames(listing); !slices.Equal(names, []string{"atlas_open"}) {
		t.Fatalf("the host lists the tools %v", names)
	}
	if got := getSentencesByTool(listing)["atlas_open"]; !slices.Equal(got, []string{atlasOpenSentence}) {
		t.Errorf("the host lists atlas_open with the sentences %q", got)
	}
}

func TestTheHostListsTheToolsOfTheOthersWhenAPluginFailsToList(t *testing.T) {
	t.Parallel()
	failingPlugin := newToolsPlugin(newReadOnlyTool("bellows_pump", "Pump the bellows with bellows_pump."))
	failingPlugin.err = errors.New("the bellows are torn")
	host := hostOver(t,
		getInstructionsAt(atlasPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("atlas_open", atlasOpenSentence))),
		getInstructionsAt("md.test.bellows", []string{"vault:read"}, failingPlugin),
		newMCPCaller(),
	)

	listing := listToolsOfHost(t, openToolsOfHost(t, host))

	if names := getToolNames(listing); !slices.Equal(names, []string{"atlas_open"}) {
		t.Errorf("the host lists the tools %v", names)
	}
}

func TestDisablingAPluginRemovesItsToolsAndTheirSentences(t *testing.T) {
	t.Parallel()
	host := hostOver(t,
		getInstructionsAt(atlasPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("atlas_open", atlasOpenSentence))),
		getInstructionsAt(zitherPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("zither_tune", zitherTuneSentence))),
		newMCPCaller(),
	)
	client := openToolsOfHost(t, host)
	if before := getToolNames(listToolsOfHost(t, client)); !slices.Equal(before, []string{"atlas_open", "zither_tune"}) {
		t.Fatalf("before the plugin is disabled the host lists the tools %v", before)
	}

	if err := setEnabled(t.Context(), host, zitherPlugin, false); err != nil {
		t.Fatal(err)
	}

	if names := getToolNames(listToolsOfHost(t, client)); !slices.Equal(names, []string{"atlas_open"}) {
		t.Errorf("after the plugin is disabled the host lists the tools %v", names)
	}
}

func TestTheToolsOfTheCallerItselfAreNotListed(t *testing.T) {
	t.Parallel()
	caller := getInstructionsAt(mcpPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("mirror_look", "Look in the mirror with mirror_look.")))
	host := hostOver(t,
		getInstructionsAt(atlasPlugin, []string{"vault:read"}, newToolsPlugin(newReadOnlyTool("atlas_open", atlasOpenSentence))),
		caller,
	)

	if names := getToolNames(listToolsOfHost(t, openToolsOfHost(t, host))); !slices.Equal(names, []string{"atlas_open"}) {
		t.Errorf("the host lists the caller the tools %v", names)
	}
}
