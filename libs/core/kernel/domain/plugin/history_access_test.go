package plugin_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestHistorySearchSwitchKeepsLocalOpeningAndAuthorizedLists(t *testing.T) {
	window := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryWindow}
	index := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryIndex}
	agent := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryAgent, PluginID: "org.example.agent", ConnectionID: "c1", ConnectionRevision: 1}
	mcp := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryMCP, PluginID: "org.example.mcp"}
	policy := plugin.HistoryPolicy{CurrentVault: "v1", Revision: 1, Grants: []plugin.HistoryGrant{
		{Scope: mcp, Use: plugin.HistoryList}, {Scope: mcp, Use: plugin.HistorySearch}, {Scope: agent, Use: plugin.HistorySendText},
	}}
	for _, tc := range []struct {
		scope   plugin.HistoryScope
		use     plugin.HistoryUse
		allowed bool
	}{
		{window, plugin.HistoryOpen, true},
		{window, plugin.HistoryList, true},
		{window, plugin.HistorySearch, false},
		{window, plugin.HistoryFind, true},
		{agent, plugin.HistoryFind, false},
		{mcp, plugin.HistoryFind, false},
		{index, plugin.HistoryIndexText, false},
		{agent, plugin.HistoryList, true},
		{agent, plugin.HistorySearch, false},
		{agent, plugin.HistoryOpen, false},
		{mcp, plugin.HistoryList, true},
		{mcp, plugin.HistorySearch, false},
	} {
		_, allowed := policy.Authorize(tc.scope, "v1", tc.use)
		if allowed != tc.allowed {
			t.Errorf("scope %v use %v: got %v, want %v", tc.scope, tc.use, allowed, tc.allowed)
		}
	}
}

func TestHistoryRejectsSelectorsOutsideTheAuthenticatedScope(t *testing.T) {
	scope := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryMCP, PluginID: "org.example.mcp"}
	policy := plugin.HistoryPolicy{CurrentVault: "v1", Revision: 1, IsSearchEnabled: true}
	if _, allowed := policy.Authorize(scope, "v1", plugin.HistoryList); allowed {
		t.Fatal("ordinary plugin permissions granted a private list")
	}
	policy.Grants = []plugin.HistoryGrant{{Scope: scope, Use: plugin.HistoryList}}
	for _, requested := range []domain.VaultID{"", "v2"} {
		if _, allowed := policy.Authorize(scope, requested, plugin.HistoryList); allowed {
			t.Errorf("accepted vault %q", requested)
		}
	}
	for _, impostor := range []plugin.HistoryScope{
		{VaultID: "v1", Channel: plugin.HistoryMCP, PluginID: "org.example.other"},
		{VaultID: "v1", Channel: plugin.HistoryMCP},
		{VaultID: "v1", Channel: plugin.HistoryWindow, PluginID: scope.PluginID},
		{VaultID: "v1", Channel: plugin.HistoryAgent, PluginID: scope.PluginID},
		{VaultID: "v1", Channel: plugin.HistoryMCP, PluginID: scope.PluginID, ConnectionID: "c1", ConnectionRevision: 1},
	} {
		if _, allowed := policy.Authorize(impostor, "v1", plugin.HistoryList); allowed {
			t.Errorf("accepted %v", impostor)
		}
	}
	ticket, allowed := policy.Authorize(scope, "v1", plugin.HistoryList)
	if !allowed || !policy.CanReturn(ticket, scope) {
		t.Fatal("the authorized server could not read its list")
	}
	policy.CurrentVault = "v2"
	if policy.CanReturn(ticket, scope) {
		t.Fatal("a result crossed a vault switch")
	}
	policy.CurrentVault = "v1"
	policy.Grants = nil
	if policy.CanReturn(ticket, scope) {
		t.Fatal("a result crossed a revocation")
	}
}

func TestHistoryAgentUsesTheSelectedConnectionForExcerpts(t *testing.T) {
	scope := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryAgent, PluginID: "org.example.agent", ConnectionID: "c1", ConnectionRevision: 1}
	policy := plugin.HistoryPolicy{CurrentVault: "v1", Revision: 1, IsSearchEnabled: true}
	ticket, allowed := policy.Authorize(scope, "v1", plugin.HistorySearch)
	if !allowed || !policy.CanReturn(ticket, scope) {
		t.Fatal("an authorized agent could not receive excerpts")
	}
	policy.Revision++
	if policy.CanReturn(ticket, scope) {
		t.Fatal("the original decision survived a consent change")
	}
	ticket, allowed = policy.Authorize(scope, "v1", plugin.HistorySearch)
	if !allowed || !policy.CanReturn(ticket, scope) {
		t.Fatal("the approved agent was denied")
	}
	fallback := scope
	fallback.ConnectionID = "c2"
	if policy.CanReturn(ticket, fallback) {
		t.Fatal("the fallback inherited consent")
	}
	scope.ConnectionRevision++
	if policy.CanReturn(ticket, scope) {
		t.Fatal("a changed connection inherited consent")
	}
}

func TestHistoryRemoteDestinationsHaveSeparateConsentForTextAndQuery(t *testing.T) {
	scope := plugin.HistoryScope{VaultID: "v1", Channel: plugin.HistoryEmbedding, PluginID: "org.example.embed", ConnectionID: "c1", ConnectionRevision: 1}
	policy := plugin.HistoryPolicy{CurrentVault: "v1", Revision: 1, IsSearchEnabled: true, Grants: []plugin.HistoryGrant{{Scope: scope, Use: plugin.HistorySendText}}}
	ticket, allowed := policy.Authorize(scope, "v1", plugin.HistorySendText)
	if !allowed || !policy.CanReturn(ticket, scope) {
		t.Fatal("consented embedding failed")
	}
	if _, allowed := policy.Authorize(scope, "v1", plugin.HistorySendQuery); allowed {
		t.Fatal("consent for texts included queries")
	}
	ranking := scope
	ranking.Channel = plugin.HistoryRanking
	if _, allowed := policy.Authorize(ranking, "v1", plugin.HistorySendText); allowed {
		t.Fatal("consent for embedding included ranking")
	}
	policy.IsSearchEnabled = false
	if policy.CanReturn(ticket, scope) {
		t.Fatal("a disabled search sent archived text")
	}
}
