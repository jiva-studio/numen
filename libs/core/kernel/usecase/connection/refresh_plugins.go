package connection

import (
	"context"
	"fmt"
	"slices"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// PluginConfiguration sends the configuration again to the running plugins.
type PluginConfiguration interface {
	// Refresh sends the configuration to each of the plugins named, and returns an error that names each
	// plugin whose send failed.
	Refresh(ctx context.Context, pluginIDs ...string) error
}

type noPluginConfiguration struct{}

func (noPluginConfiguration) Refresh(context.Context, ...string) error { return nil }

// RefreshPlugins sends the configuration again to each plugin whose rows in force name a connection.
type RefreshPlugins struct {
	uses          Uses
	configuration PluginConfiguration
	report        func(error)
}

// NewRefreshPlugins returns the use case that configures the plugins that use a connection again.
func NewRefreshPlugins(deps Deps) *RefreshPlugins {
	return &RefreshPlugins{uses: deps.base.uses, configuration: deps.base.configuration, report: deps.base.report}
}

// Execute sends the configuration again to each plugin whose rows in force name the connection, once for
// each plugin. The application is not a plugin. A plugin that cannot be configured is reported and the
// others are sent theirs: it is configured on its next start. An ended context is returned.
func (u *RefreshPlugins) Execute(ctx context.Context, connectionID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	uses, err := u.uses.ListUses(connectionID)
	if err != nil {
		return err
	}
	var pluginIDs []string
	for _, one := range uses {
		if !settingsdomain.IsAppOwner(one.PluginID) && !slices.Contains(pluginIDs, one.PluginID) {
			pluginIDs = append(pluginIDs, one.PluginID)
		}
	}
	if len(pluginIDs) == 0 {
		return nil
	}
	if err := u.configuration.Refresh(ctx, pluginIDs...); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		u.report(fmt.Errorf("send the configuration after connection %s changed: %w", connectionID, err))
	}
	return nil
}
