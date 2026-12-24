// Package historyaccess authorizes history tool requests against live plugin and vault state.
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

// Source reads the current vault and the live invocation of a provider.
type Source struct {
	GetCurrentVaultID func() domain.VaultID
	GetActiveCall     func(providerID, selector string) (modelcall.ActiveCall, bool)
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
	if !ok || !h.isTrustedCaller(caller, callerID, selector) {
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
	values := h.settings.GetPluginSettings(archiveID)
	policy := plugindomain.HistoryPolicy{CurrentVault: vaultID, IsSearchEnabled: isHistorySearchEnabled(values)}
	scope := plugindomain.HistoryScope{PluginID: callerID, VaultID: vaultID}
	if isMCPListener(plugins, callerID) && selector == "" && caller.ConnectionID == "" {
		scope.Channel = plugindomain.HistoryMCP
		policy.ExternalPluginID = callerID
		policy.IsSearchEnabled = policy.IsSearchEnabled && h.canUseHistory(plugins, callerID)
		return scope, policy, nil
	}
	return h.getAgentHistoryAccess(plugins, scope, policy, selector)
}

func (h Access) isTrustedCaller(caller plugindomain.Caller, callerID, selector string) bool {
	return callerID != "" && caller.PluginID == callerID && h.settings != nil &&
		(caller.ConnectionID == "" || selector == "" || caller.ConnectionID == selector) &&
		h.registry.IsEnabled(callerID)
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

func isHistorySearchEnabled(values map[string]any) bool {
	value, exists := values["searchEnabled"]
	return !exists || value == true || value == "true"
}

func isMCPListener(plugins []plugindomain.Info, callerID string) bool {
	for _, info := range plugins {
		if info.ID != callerID || !info.HasBackend || !slices.Contains(info.Permissions, manifest.PermissionVaultRead) {
			continue
		}
		return slices.ContainsFunc(info.Contributions, func(one plugindomain.Contribution) bool {
			return one.Kind == plugindomain.ContributionListeners && slices.ContainsFunc(one.Items, func(listener plugindomain.ContributionItem) bool {
				return listener.Text == "mcp"
			})
		})
	}
	return false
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
