package plugin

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

type historySource interface {
	GetCurrentVaultID() domain.VaultID
	GetActiveCall(providerID, selector string) (modelcall.ActiveCall, bool)
}

type historySettings interface {
	GetPluginSettings(pluginID string) map[string]any
}

// SetHistoryAccess supplies the live host state used for history tools.
func (h *ToolHost) SetHistoryAccess(source historySource, settings historySettings) {
	h.history = source
	h.settings = settings
}

// GetHistoryAccess resolves the caller against the host's current vault and live provider call.
func (h ToolHost) GetHistoryAccess(ctx context.Context, callerID, selector string) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
	caller, ok := plugindomain.GetCaller(ctx)
	if !ok || caller.PluginID != callerID || callerID == "" || h.history == nil || h.settings == nil ||
		(caller.ConnectionID != "" && selector != "" && caller.ConnectionID != selector) ||
		!h.IsEnabled(callerID) {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	vaultID := h.history.GetCurrentVaultID()
	if vaultID == "" {
		return plugindomain.HistoryScope{}, plugindomain.HistoryPolicy{}, errHistoryAccess
	}
	plugins := h.GetPluginInfos()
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

func (h ToolHost) getHistoryProvider(plugins []plugindomain.Info) string {
	var providerID string
	for _, info := range plugins {
		if !slices.Contains(info.Capabilities, "search.collection") || !h.IsEnabled(info.ID) {
			continue
		}
		if providerID != "" {
			return ""
		}
		providerID = info.ID
	}
	return providerID
}

func (h ToolHost) isHistorySearchEnabled(providerID string) bool {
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

func (h ToolHost) getListenerHistoryAccess(scope plugindomain.HistoryScope, policy plugindomain.HistoryPolicy) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
	scope.Channel = plugindomain.HistoryMCP
	if h.settings.GetPluginSettings(scope.PluginID)["allowChatHistory"] == string(scope.VaultID) {
		for _, use := range []plugindomain.HistoryUse{plugindomain.HistoryList, plugindomain.HistoryOpen, plugindomain.HistorySearch} {
			policy.Grants = append(policy.Grants, plugindomain.HistoryGrant{Scope: scope, Use: use})
		}
	}
	return scope, policy, nil
}

func (h ToolHost) getAgentHistoryAccess(plugins []plugindomain.Info, scope plugindomain.HistoryScope, policy plugindomain.HistoryPolicy, selector string) (plugindomain.HistoryScope, plugindomain.HistoryPolicy, error) {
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

func (h ToolHost) canUseHistory(plugins []plugindomain.Info, pluginID string) bool {
	if settings.IsAppOwner(pluginID) {
		return true
	}
	for _, info := range plugins {
		if info.ID == pluginID {
			return h.IsEnabled(pluginID) && slices.Contains(info.Permissions, manifest.PermissionChatRead)
		}
	}
	return false
}
