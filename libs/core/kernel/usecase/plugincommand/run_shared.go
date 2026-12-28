package plugincommand

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/core/kernel/internal/commandrun"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func (u RunCommand) runAnyHandler(ctx context.Context, v domain.Vault, call plugin.CommandCall) (plugin.CommandResult, error) {
	return u.runHandlers(ctx, v, call, map[string]bool{}, nil)
}

// runOtherHandlers runs the call in the plugins but the one it names, which answered unavailable. An item of that plugin
// means nothing to them.
func (u RunCommand) runOtherHandlers(ctx context.Context, v domain.Vault, call plugin.CommandCall, unavailable error) (plugin.CommandResult, error) {
	tried := map[string]bool{call.PluginID: true}
	call.ItemID = ""
	return u.runHandlers(ctx, v, call, tried, unavailable)
}

func (u RunCommand) runHandlers(
	ctx context.Context, v domain.Vault, call plugin.CommandCall, tried map[string]bool, unavailable error,
) (plugin.CommandResult, error) {
	// The settings choose the handlers that go first; the others run where none of those can start.
	for _, run := range []commandrun.Runner{u.run.Runner, u.run.WithoutConfig()} {
		for _, one := range u.list.ListSharedHandlers(call.Command) {
			if tried[one.PluginID] || !run.IsAvailable(ctx, v, one, call.Path) {
				continue
			}
			tried[one.PluginID] = true
			attempt := call
			attempt.PluginID = one.PluginID
			result, err := run.Run(ctx, v, attempt)
			if !errors.Is(err, domain.ErrUnavailable) {
				return result, err
			}
			if unavailable == nil {
				unavailable = err
			}
		}
	}
	if unavailable != nil {
		return plugin.CommandResult{}, unavailable
	}
	return plugin.CommandResult{}, fmt.Errorf("%w: no plugin handles %s over %q", plugin.ErrBadArguments, call.Command, call.Path)
}
