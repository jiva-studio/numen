// Package historyaccess resolves history tool requests against live plugin and vault state.
package historyaccess

import (
	"context"
	"errors"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/modelcall"
	plugindomain "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

var errHistoryAccess = errors.New("chat history is unavailable to the caller")

type Source interface {
	GetCurrentVaultID() domain.VaultID
	GetActiveCall(providerID, selector string) (modelcall.ActiveCall, bool)
}

type Settings interface {
	GetPluginSettings(pluginID string) map[string]any
}

// Registry identifies the enabled plugins and their permissions.
type Registry interface {
	GetPluginInfos() []plugindomain.Info
	IsEnabled(pluginID string) bool
}

// Access checks history permissions for tool callbacks.
type Access struct {
	history  Source
	settings Settings
	registry Registry
}

// NewAccess reads the live plugin settings and provider calls for each decision.
func NewAccess(registry Registry, source Source, settings Settings) Access {
	return Access{history: source, settings: settings, registry: registry}
}

// GetHistoryAccess resolves the caller against the host's current vault and live provider call.
func (h Access) GetHistoryAccess(ctx context.Context, callerID, selector string) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
	caller, ok := plugindomain.GetCaller(ctx)
	if !ok || caller.PluginID != callerID || callerID == "" || h.history == nil || h.settings == nil ||
		(caller.ConnectionID != "" && selector != "" && caller.ConnectionID != selector) ||
		!h.registry.IsEnabled(callerID) {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	vaultID := h.history.GetCurrentVaultID()
	if vaultID == "" {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	plugins := h.registry.GetPluginInfos()
	archiveID := h.getHistoryProvider(plugins)
	if archiveID == "" {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	policy := plugindomain.HistoryPolicy{CurrentVault: vaultID, IsSearchEnabled: h.isHistorySearchEnabled(archiveID)}
	scope := plugindomain.HistoryScope{PluginID: callerID, VaultID: vaultID}
	if isExternalListener(plugins, callerID) && selector == "" && caller.ConnectionID == "" {
		return h.getListenerHistoryAccess(scope, policy)
	}
	return h.getAgentHistoryAccess(plugins, scope, policy, selector)
}

func (h Access) getHistoryProvider(plugins []plugindomain.Info) string {
	var providerID string
	for _, info := range plugins {
		if !slices.Contains(info.Capabilities, "search.collection") || !h.registry.IsEnabled(info.ID) {
			continue
		}
		if providerID != "" {
			return ""
		}
		providerID = info.ID
	}
	return providerID
}

func (h Access) isHistorySearchEnabled(providerID string) bool {
	value, exists := h.settings.GetPluginSettings(providerID)["searchEnabled"]
	return !exists || value == true || value == "true"
}

func isExternalListener(plugins []plugindomain.Info, callerID string) bool {
	for _, info := range plugins {
		if info.ID != callerID || !info.HasBackend {
			continue
		}
		return slices.ContainsFunc(info.Contributions, func(one plugindomain.Contribution) bool {
			return one.Kind == plugindomain.ContributionListeners
		})
	}
	return false
}

func (h Access) getListenerHistoryAccess(scope plugindomain.HistoryScope, policy plugindomain.HistoryPolicy) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
	scope.Channel = plugindomain.HistoryMCP
	if h.settings.GetPluginSettings(scope.PluginID)["allowChatHistory"] == string(scope.VaultID) {
		for _, use := range []plugindomain.HistoryUse{plugindomain.HistoryList, plugindomain.HistoryOpen, plugindomain.HistorySearch} {
			policy.Grants = append(policy.Grants, plugindomain.HistoryGrant{Scope: scope, Use: use})
		}
	}
	return scope, policy, nil
}

func (h Access) getAgentHistoryAccess(
	plugins []plugindomain.Info, scope plugindomain.HistoryScope, policy plugindomain.HistoryPolicy, selector string,
) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
	call, ok := h.history.GetActiveCall(scope.PluginID, selector)
	if !ok || !call.IsWindow || call.Operation != "acp.task" || call.VaultID != scope.VaultID ||
		(selector != "" && selector != call.ConnectionID) ||
		!h.canUseHistory(plugins, scope.PluginID) || !h.canUseHistory(plugins, call.OwnerID) {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	scope.Channel = plugindomain.HistoryAgent
	scope.ConnectionID = call.ConnectionID
	scope.ConnectionRevision = call.ConnectionRevision
	policy.Revision = call.Serial
	return scope, policy, nil
}

func (h Access) canUseHistory(plugins []plugindomain.Info, pluginID string) bool {
	if settings.IsAppOwner(pluginID) {
		return true
	}
	for _, info := range plugins {
		if info.ID == pluginID {
			return h.registry.IsEnabled(pluginID) && slices.Contains(info.Permissions, manifest.PermissionChatRead)
		}
	}
	return false
}
