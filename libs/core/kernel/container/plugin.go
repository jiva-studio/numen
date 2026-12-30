package container

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"
	"github.com/jiva-studio/numen/libs/plugin/catalog/manifest"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

// configRefresher sends the configuration again to the plugins that were not given it yet.
type configRefresher interface {
	// Refresh configures the running plugins that were not given their configuration yet, and the
	// plugins named in forced.
	Refresh(ctx context.Context, forced ...string) error
}

// pluginBinding gives the host the mode and the vault path the plugins run under.
type pluginBinding interface {
	SetSafeMode(enabled bool)
	SetVaultPath(path string)
}

type pluginEventEmitter interface {
	EmitEvent(event string)
	// EmitFilesChanged emits the onFilesChanged event of the vault to the plugins that take a file of one of
	// the types.
	EmitFilesChanged(vaultID string, types []domain.FileType)
	// SetWhenConfig gives the settings the conditions of activation events read as config.
	SetWhenConfig(getConfig func() map[string]any)
}

// pluginRetrier starts a plugin once, as any use of it does.
type pluginRetrier interface {
	// RetryPlugin answers why the start failed where it did.
	RetryPlugin(ctx context.Context, pluginID string) (*plugin.Failure, error)
}

type pluginSettingDeclarer interface {
	settingDeclarations
	otherTargets
}

type otherTargets interface {
	// ListPluginsOfOtherTargets returns the ids of the installed plugins that do not run in this application.
	ListPluginsOfOtherTargets() []string
}

type settingDeclarations interface {
	// GetPluginSettingDeclarations returns the settings the manifest of the plugin declares, and
	// false for a plugin the host does not know.
	GetPluginSettingDeclarations(pluginID string) ([]manifest.Setting, bool)
}

// pluginLifecycle keeps one plugin stopped during a change, stops all when the host shuts down, and starts the ones that stay running.
type pluginLifecycle interface {
	RunStopped(ctx context.Context, pluginID string, run func() error) error
	TeardownAll(ctx context.Context, gracePeriod time.Duration) error
	KeepAll(ctx context.Context)
}
