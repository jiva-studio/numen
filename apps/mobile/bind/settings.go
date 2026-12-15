package bind

import (
	"context"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

// SetSettingsFile names the settings file whose plugin settings the core applies at start. It is called before
// Start; a core started without one gives every plugin the defaults of its manifest.
func (c *Core) SetSettingsFile(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.settingsFile = path
}

// applySettingsFile applies the named settings file to the plugins and returns the configuration that reads it,
// with the notices of the file.
func (c *Core) applySettingsFile(ctx context.Context, cfg container.Config, plugins mobilePlugins, res *container.Resources) (container.Config, []string, error) {
	if c.settingsFile == "" {
		return cfg, nil, nil
	}
	cfg.SettingsPath = c.settingsFile
	applied, err := cfg.OpenApplySettings(plugins.execution, plugins.preferences, res).Execute(ctx)
	if err != nil {
		return cfg, nil, err
	}
	return cfg.WithAppliedSettings(plugins.execution, plugins.preferences, res, applied), applied.Notices, nil
}
