package core

import (
	"context"
	"path/filepath"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
)

// settingsFileName is the settings file the core keeps in its folder when the platform names none.
const settingsFileName = "numen.json"

// SetSettingsFile names the settings file whose plugin settings the core applies at start and into which the host
// writes the settings the plugins change. It is called before Start; a core started without one keeps its settings
// in numen.json of the folder it is started in.
func (c *Core) SetSettingsFile(path string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.platform.SettingsFile = path
}

func (c *Core) applySettingsFile(ctx context.Context, dir string, cfg container.Config, plugins mobilePlugins, res *container.Resources) (container.Config, []string, error) {
	cfg.SettingsPath = c.platform.SettingsFile
	if cfg.SettingsPath == "" {
		cfg.SettingsPath = filepath.Join(dir, settingsFileName)
	}
	applied, err := cfg.OpenApplySettings(plugins.execution, plugins.preferences, res).Execute(ctx)
	if err != nil {
		return cfg, nil, err
	}
	return cfg.WithAppliedSettings(plugins.execution, plugins.preferences, res, applied), applied.Notices, nil
}
