package plugincommand

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (u RunCommand) runAnyHandler(ctx context.Context, v domain.Vault, call plugin.CommandCall) (plugin.CommandResult, error) {
	return u.runHandlers(ctx, v, call, nil)
}

func (u RunCommand) runOtherHandlers(ctx context.Context, v domain.Vault, call plugin.CommandCall, unavailable error) (plugin.CommandResult, error) {
	// An item of the named plugin means nothing to the others.
	call.ItemID = ""
	return u.runHandlers(ctx, v, call, unavailable)
}

func (u RunCommand) runHandlers(ctx context.Context, v domain.Vault, call plugin.CommandCall, unavailable error) (plugin.CommandResult, error) {
	available := listAvailable(ctx, u.run, v, u.list.ListSharedHandlers(call.Command), call.Path)
	for _, one := range putChosenFirst(u.run, available) {
		if one.PluginID == call.PluginID {
			continue
		}
		attempt := call
		attempt.PluginID = one.PluginID
		result, err := u.run.Run(ctx, v, attempt)
		if !errors.Is(err, domain.ErrUnavailable) {
			return result, err
		}
		if unavailable == nil {
			unavailable = err
		}
	}
	if unavailable != nil {
		return plugin.CommandResult{}, unavailable
	}
	return plugin.CommandResult{}, fmt.Errorf("%w: no plugin handles %s over %q", plugin.ErrBadArguments, call.Command, call.Path)
}
