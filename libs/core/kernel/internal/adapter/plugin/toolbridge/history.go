package toolbridge

import (
	"context"
	"slices"

	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
	v1 "github.com/jiva-studio/numen/libs/shared/protocol/gen/numen/v1"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
)

// historyAccess resolves a caller from the authenticated host invocation. A connection selector
// can narrow that invocation to a verified connection.
type historyAccess interface {
	GetHistoryAccess(context.Context, string, string) (plugin.HistoryScope, plugin.HistoryPolicy, error)
}

func getHistoryUse(one tool) plugin.HistoryUse {
	switch one.spec.GetName() {
	case "chat_list":
		return plugin.HistoryList
	case "chat_read":
		return plugin.HistoryOpen
	case "library_search":
		return plugin.HistorySearch
	}
	if slices.Contains(one.spec.GetRequires(), manifest.PermissionChatRead) {
		return plugin.HistoryOpen
	}
	return 0
}

func (c *Catalog) getHistoryAccess(ctx context.Context, callerID, selector string) (plugin.HistoryScope, plugin.HistoryPolicy, bool) {
	host, ok := c.plugins.host.(historyAccess)
	if !ok || callerID == "" || !c.plugins.host.IsEnabled(callerID) {
		return plugin.HistoryScope{}, plugin.HistoryPolicy{}, false
	}
	scope, policy, err := host.GetHistoryAccess(ctx, callerID, selector)
	if err != nil || scope.PluginID != callerID || selector != "" && scope.ConnectionID != selector {
		return plugin.HistoryScope{}, plugin.HistoryPolicy{}, false
	}
	return scope, policy, scope.Channel == plugin.HistoryAgent || scope.Channel == plugin.HistoryMCP
}

func (c *Catalog) canListHistoryTool(ctx context.Context, callerID string, one tool) bool {
	use := getHistoryUse(one)
	if use == 0 || use == plugin.HistorySearch {
		return true
	}
	scope, policy, ok := c.getHistoryAccess(ctx, callerID, "")
	if !ok {
		return false
	}
	_, allowed := policy.Authorize(scope, scope.VaultID, use)
	return allowed
}

func (c *Catalog) hasRequiredPermissions(ctx context.Context, callerID string, permissions []string, one tool) bool {
	required := one.spec.GetRequires()
	if hasAll(permissions, required) {
		return true
	}
	if !slices.Contains(required, manifest.PermissionChatRead) || getHistoryUse(one) == plugin.HistorySearch {
		return false
	}
	scope, policy, ok := c.getHistoryAccess(ctx, callerID, "")
	if !ok || scope.Channel != plugin.HistoryMCP {
		return false
	}
	_, granted := policy.Authorize(scope, scope.VaultID, getHistoryUse(one))
	return granted && hasAll(append(slices.Clone(permissions), manifest.PermissionChatRead), required)
}

func (c *Catalog) callAllowedTool(ctx context.Context, callerID string, one tool, call *v1.CallToolRequest) (*v1.CallToolResponse, error) {
	use := getHistoryUse(one)
	if use == 0 {
		return c.plugins.callTool(ctx, one, call)
	}
	scope, policy, ok := c.getHistoryAccess(ctx, callerID, call.GetConnectionId())
	ticket, allowed := policy.Authorize(scope, domain.VaultID(call.GetVaultId()), use)
	allowed = allowed && ok && (scope.Channel != plugin.HistoryAgent || call.GetConnectionId() != "")
	if use == plugin.HistorySearch {
		selection, failure := selectLibrarySources(call, allowed)
		if failure != nil {
			return failure, nil
		}
		if !selection.hasHistory {
			return c.plugins.callTool(ctx, one, selection.call)
		}
	}
	if !allowed {
		return denyHistory(), nil
	}
	result, err := c.plugins.callTool(ctx, one, call)
	recipient, latest, ok := c.getHistoryAccess(ctx, callerID, call.GetConnectionId())
	if !ok || !latest.CanReturn(ticket, recipient) || !c.canReturnTool(ctx, callerID, one) {
		return denyHistory(), nil
	}
	return result, err
}

func (c *Catalog) canReturnTool(ctx context.Context, callerID string, one tool) bool {
	permissions := c.plugins.getPermissions(callerID)
	return c.plugins.host.IsEnabled(one.pluginID) && hasPermission(permissions, one.spec.GetEffect()) && c.hasRequiredPermissions(ctx, callerID, permissions, one)
}

func denyHistory() *v1.CallToolResponse {
	return &v1.CallToolResponse{Error: v1.ErrorCode_ERROR_CODE_NOT_FOUND}
}
