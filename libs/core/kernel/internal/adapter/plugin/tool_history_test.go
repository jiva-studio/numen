package plugin

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/historyaccess"
)

const (
	historyAgentID  = "md.example.agent"
	historyPluginID = "md.example.archive"
	mcpPluginID     = "md.example.external"
	chatViewID      = "md.example.chat"
)

type historyFixture struct {
	vaultID             domain.VaultID
	call                modelcall.ActiveCall
	permissions         []string
	config              map[string]map[string]any
	disabled            string
	listener            string
	externalPermissions []string
}

func (f *historyFixture) GetCurrentVaultID() domain.VaultID { return f.vaultID }
func (f *historyFixture) GetActiveCall(providerID, _ string) (modelcall.ActiveCall, bool) {
	return f.call, providerID == historyAgentID
}
func (f *historyFixture) GetPluginSettings(id string) map[string]any { return f.config[id] }
func (f *historyFixture) GetPluginInfos() []plugindomain.Info {
	return []plugindomain.Info{
		{ID: historyPluginID, Capabilities: []string{"search.collection"}},
		{ID: chatViewID, HasFrontend: true, Permissions: []string{"chat:read"}},
		{ID: historyAgentID, HasBackend: true, Permissions: f.permissions},
		{ID: mcpPluginID, HasBackend: true, Permissions: f.externalPermissions, Contributions: []plugindomain.Contribution{
			{Kind: plugindomain.ContributionListeners, Items: []plugindomain.ContributionItem{{Text: f.listener}}},
		}},
	}
}
func (f *historyFixture) IsEnabled(id string) bool { return id != f.disabled }

func newHistoryHost() (ToolHost, *historyFixture) {
	f := &historyFixture{
		vaultID: "v1", permissions: []string{"chat:read"}, listener: "mcp", externalPermissions: []string{"vault:read", "index:read"},
		call: modelcall.ActiveCall{
			OwnerID: chatViewID, IsWindow: true, Operation: "acp.task", VaultID: "v1",
			ConnectionID: "c1", ConnectionRevision: 1, Serial: 1,
		},
		config: map[string]map[string]any{historyPluginID: {}, mcpPluginID: {}},
	}
	source := historyaccess.Source{GetCurrentVaultID: f.GetCurrentVaultID, GetActiveCall: f.GetActiveCall}
	host := NewToolHost(nil, f).WithHistoryAccess(historyaccess.NewAccess(f, source, f))
	return host, f
}

func TestHistoryAgentNeedsAuthenticatedWindowAndLiveConnection(t *testing.T) {
	host, f := newHistoryHost()
	ctx := plugindomain.WithCaller(t.Context(), plugindomain.Caller{PluginID: historyAgentID})
	scope, policy, err := host.GetHistoryAccess(ctx, historyAgentID, "c1")
	if err != nil {
		t.Fatal(err)
	}
	ticket, ok := policy.Authorize(scope, "v1", plugindomain.HistorySearch)
	if !ok {
		t.Fatal("agent search must default to enabled")
	}
	if _, _, err := host.GetHistoryAccess(t.Context(), historyAgentID, "c1"); err == nil {
		t.Fatal("unauthenticated caller")
	}
	if _, _, err := host.GetHistoryAccess(ctx, mcpPluginID, ""); err == nil {
		t.Fatal("forged caller")
	}
	if _, _, err := host.GetHistoryAccess(ctx, historyAgentID, "c2"); err == nil {
		t.Fatal("forged selector")
	}
	f.call.Serial++
	recipient, latest, err := host.GetHistoryAccess(ctx, historyAgentID, "c1")
	if err != nil || latest.CanReturn(ticket, recipient) {
		t.Fatal("a replacement call inherited the previous result")
	}
	f.config[historyPluginID]["searchEnabled"] = false
	scope, policy, err = host.GetHistoryAccess(ctx, historyAgentID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, allowed := policy.Authorize(scope, "v1", plugindomain.HistoryList); !allowed {
		t.Fatal("the agent must retain metadata access")
	}
	if _, allowed := policy.Authorize(scope, "v1", plugindomain.HistorySearch); allowed {
		t.Fatal("search remained available")
	}
}

func TestHistoryRejectsNestedAndInactiveAgentRequests(t *testing.T) {
	ctx := plugindomain.WithCaller(t.Context(), plugindomain.Caller{PluginID: historyAgentID})
	for name, change := range map[string]func(*historyFixture){
		"backend":          func(f *historyFixture) { f.call.IsWindow = false },
		"other view":       func(f *historyFixture) { f.call.OwnerID = "md.example.other" },
		"other operation":  func(f *historyFixture) { f.call.Operation = "llm.chat" },
		"other vault":      func(f *historyFixture) { f.vaultID = "v2" },
		"no vault":         func(f *historyFixture) { f.vaultID = "" },
		"no permission":    func(f *historyFixture) { f.permissions = []string{"vault:read"} },
		"disabled history": func(f *historyFixture) { f.disabled = historyPluginID },
		"disabled caller":  func(f *historyFixture) { f.disabled = historyAgentID },
		"disabled owner":   func(f *historyFixture) { f.disabled = chatViewID },
	} {
		t.Run(name, func(t *testing.T) {
			host, f := newHistoryHost()
			change(f)
			if _, _, err := host.GetHistoryAccess(ctx, historyAgentID, "c1"); err == nil {
				t.Fatal("unexpected history access")
			}
		})
	}
}

func TestHistoryMCPUsesOrdinaryPermissionsInTheCurrentVault(t *testing.T) {
	host, f := newHistoryHost()
	ctx := plugindomain.WithCaller(t.Context(), plugindomain.Caller{PluginID: mcpPluginID})
	scope, policy, err := host.GetHistoryAccess(ctx, mcpPluginID, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, allowed := policy.Authorize(scope, "v1", plugindomain.HistoryList); !allowed {
		t.Fatal("vault:read must permit the list")
	}
	if _, allowed := policy.Authorize(scope, "v2", plugindomain.HistoryList); allowed {
		t.Fatal("metadata crossed vaults")
	}
	for _, use := range []plugindomain.HistoryUse{plugindomain.HistoryOpen, plugindomain.HistorySearch} {
		if _, allowed := policy.Authorize(scope, "v1", use); allowed {
			t.Fatal("vault:read exposed message text")
		}
	}
	if _, _, err := host.GetHistoryAccess(ctx, mcpPluginID, "c1"); err == nil {
		t.Fatal("MCP inherited a provider connection")
	}
	f.externalPermissions = nil
	if _, _, err := host.GetHistoryAccess(ctx, mcpPluginID, ""); err == nil {
		t.Fatal("listener lacked vault:read")
	}
	f.externalPermissions = []string{"vault:read"}
	f.listener = "other"
	if _, _, err := host.GetHistoryAccess(ctx, mcpPluginID, ""); err == nil {
		t.Fatal("unrelated listener")
	}
}
