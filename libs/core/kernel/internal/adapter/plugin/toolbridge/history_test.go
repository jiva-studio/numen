package toolbridge_test

import (
	"context"
	"io"
	"slices"
	"sync"
	"testing"

	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/plugin/toolbridge"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/testsupport"
)

type historyHost struct {
	*pluginHost
	mu     sync.Mutex
	scope  plugin.HistoryScope
	policy plugin.HistoryPolicy
}

func (h *historyHost) GetHistoryAccess(context.Context, string, string) (plugin.HistoryScope, plugin.HistoryPolicy, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.scope, h.policy, nil
}

func newHistoryCatalog(t *testing.T, channel plugin.HistoryChannel) (*toolbridge.Catalog, *historyHost, *toolPlugin) {
	t.Helper()
	tools := &toolPlugin{tools: []*v1.PluginTool{
		{Name: "chat_list", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY, Requires: []string{"chat:read"}},
		{Name: "library_search", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY, Requires: []string{"index:read"}},
		{Name: "note_search", Effect: v1.ToolEffect_TOOL_EFFECT_READ_ONLY},
	}}
	host := newPluginHost(t, map[string]*toolPlugin{gardenPlugin: tools})
	host.setPermissions(callerPlugin, "vault:read", "index:read", "chat:read")
	access := &historyHost{pluginHost: host, scope: plugin.HistoryScope{Channel: channel, VaultID: "v1", PluginID: callerPlugin},
		policy: plugin.HistoryPolicy{CurrentVault: "v1", Revision: 1, IsSearchEnabled: true}}
	if channel == plugin.HistoryAgent {
		access.scope.ConnectionID = "connection"
		access.scope.ConnectionRevision = 1
	} else {
		host.setPermissions(callerPlugin, "vault:read", "index:read")
	}
	listings := toolbridge.Listings{Configs: host, Files: filesIn(t, ""), Revision: func() string { return "r1" }}
	return toolbridge.NewCatalog(host, access, listings, testsupport.NewClock(), io.Discard), access, tools
}

func invokeHistoryTool(t *testing.T, catalog *toolbridge.Catalog, name, arguments string) *v1.CallToolResponse {
	t.Helper()
	return invokeHistoryCall(t, catalog, &v1.CallToolRequest{Name: name, VaultId: "v1", Arguments: []byte(arguments)})
}

func invokeHistoryCall(t *testing.T, catalog *toolbridge.Catalog, call *v1.CallToolRequest) *v1.CallToolResponse {
	t.Helper()
	res, err := catalog.CallTool(t.Context(), callerPlugin, call)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestHistoryToolsCheckTheMCPGrantOnListingAndInvocation(t *testing.T) {
	catalog, host, _ := newHistoryCatalog(t, plugin.HistoryMCP)
	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Equal(names, []string{"library_search", "note_search"}) {
		t.Fatalf("tools before consent: %v", names)
	}
	host.takeStarts()
	if got := invokeHistoryTool(t, catalog, "chat_list", "{}"); got.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
		t.Fatalf("unauthorized list: %v", got)
	}
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Fatalf("unauthorized call started %v", starts)
	}
	host.policy.Grants = []plugin.HistoryGrant{{Scope: host.scope, Use: plugin.HistoryList}}
	host.policy.IsSearchEnabled = false
	if names := getNames(catalog.ListTools(t.Context(), callerPlugin)); !slices.Contains(names, "chat_list") {
		t.Fatalf("authorized listing: %v", names)
	}
	if got := invokeHistoryTool(t, catalog, "chat_list", "{}"); got.GetResult().GetText() != "chat_list" {
		t.Fatalf("authorized list: %v", got)
	}
	host.policy.Grants = nil
	if got := invokeHistoryTool(t, catalog, "chat_list", "{}"); got.GetResult() != nil {
		t.Fatalf("cached listing survived revocation: %v", got)
	}
}

func TestHistoryAccessIsRecheckedBeforeReturningToolOutput(t *testing.T) {
	for _, change := range []string{"switch", "vault", "connection", "consent"} {
		t.Run(change, func(t *testing.T) {
			channel := plugin.HistoryAgent
			if change == "consent" {
				channel = plugin.HistoryMCP
			}
			catalog, host, tools := newHistoryCatalog(t, channel)
			host.policy.Grants = []plugin.HistoryGrant{{Scope: host.scope, Use: plugin.HistoryList}, {Scope: host.scope, Use: plugin.HistorySearch}}
			tools.onCall = func(*v1.CallToolRequest) {
				host.mu.Lock()
				defer host.mu.Unlock()
				switch change {
				case "switch":
					host.policy.IsSearchEnabled = false
				case "vault":
					host.policy.CurrentVault = "v2"
				case "connection":
					host.scope.ConnectionRevision++
				case "consent":
					host.policy.Grants = nil
				}
			}
			call := &v1.CallToolRequest{Name: "library_search", VaultId: "v1", ConnectionId: host.scope.ConnectionID, Arguments: []byte(`{"query":"wolves","kinds":["chat"]}`)}
			if got := invokeHistoryCall(t, catalog, call); got.GetResult() != nil || got.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
				t.Fatalf("history returned after %s: %v", change, got)
			}
			if got := invokeHistoryTool(t, catalog, "note_search", `{"query":"wolves"}`); got.GetResult().GetText() != "note_search" {
				t.Fatalf("unrelated tool: %v", got)
			}
		})
	}
}

func TestLibrarySearchRestrictsOnlyImplicitSources(t *testing.T) {
	catalog, host, tools := newHistoryCatalog(t, plugin.HistoryMCP)
	received := make(chan string, 1)
	tools.onCall = func(call *v1.CallToolRequest) { received <- string(call.GetArguments()) }
	for _, tc := range []struct{ in, want string }{
		{`{"query":"wolves"}`, `{"kinds":["note","file"],"query":"wolves"}`},
		{`{"query":"wolves","kinds":[]}`, `{"kinds":["note","file"],"query":"wolves"}`},
		{`{"query":"wolves","kinds":["file"]}`, `{"query":"wolves","kinds":["file"]}`},
		{`{"query":"wolves","folder":"notes"}`, `{"query":"wolves","folder":"notes"}`},
	} {
		if got := invokeHistoryTool(t, catalog, "library_search", tc.in); got.GetResult().GetText() != "library_search" {
			t.Fatalf("file search: %v", got)
		}
		if got := <-received; got != tc.want {
			t.Errorf("arguments: got %q, want %q", got, tc.want)
		}
	}
	host.takeStarts()
	for _, in := range []string{`{"query":"wolves","kinds":["chat"]}`, `{"query":"wolves","kinds":["file","chat"]}`, `{"query":"wolves","folder":"notes","kinds":["chat"]}`} {
		if got := invokeHistoryTool(t, catalog, "library_search", in); !got.GetResult().GetIsError() {
			t.Fatalf("explicit chat search: %v", got)
		}
	}
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Fatalf("denied searches started %v", starts)
	}
}

func TestHistoryRejectsAClaimedConnectionOrVault(t *testing.T) {
	catalog, host, _ := newHistoryCatalog(t, plugin.HistoryAgent)
	catalog.ListTools(t.Context(), callerPlugin)
	host.takeStarts()
	for _, call := range []*v1.CallToolRequest{
		{Name: "chat_list", VaultId: "v1"},
		{Name: "chat_list", VaultId: "v2", ConnectionId: "connection"},
		{Name: "chat_list", VaultId: "v1", ConnectionId: "other"},
		{Name: "chat_list", VaultId: "v1", ConnectionId: "connection", Context: map[string]string{"Numen-Caller": "plugin:other"}},
	} {
		if call.GetContext() != nil {
			host.scope.PluginID = "other"
		}
		res, err := catalog.CallTool(t.Context(), callerPlugin, call)
		if err != nil || res.GetResult() != nil || res.GetError() != v1.ErrorCode_ERROR_CODE_NOT_FOUND {
			t.Fatalf("claimed scope %v: %v, %v", call, res, err)
		}
	}
	if starts := host.takeStarts(); len(starts) != 0 {
		t.Fatalf("forged claims reached %v", starts)
	}
}
