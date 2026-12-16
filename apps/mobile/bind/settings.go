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
	c.platform.SettingsFile = path
}

func (c *Core) applySettingsFile(ctx context.Context, cfg container.Config, plugins mobilePlugins, res *container.Resources) (container.Config, []string, error) {
	if c.platform.SettingsFile == "" {
		return cfg, nil, nil
	}
	cfg.SettingsPath = c.platform.SettingsFile
	applied, err := cfg.OpenApplySettings(plugins.execution, plugins.preferences, res).Execute(ctx)
	if err != nil {
		return cfg, nil, err
	}
	return cfg.WithAppliedSettings(plugins.execution, plugins.preferences, res, applied), applied.Notices, nil
}
