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

func (c *Core) applySettingsFile(ctx context.Context, dir string, cfg container.Config, plugins mobilePlugins, res *container.Resources) (container.Config, error) {
	cfg.SettingsPath = c.platform.SettingsFile
	// gomutants:disable-next-line BRANCH_IF reason="the settings store falls back to numen.json beside vaults.json, which makeConfig keeps in the same folder, so an empty path names the same file"
	if cfg.SettingsPath == "" {
		// gomutants:disable-next-line STATEMENT_REMOVE reason="the settings store falls back to numen.json beside vaults.json, which makeConfig keeps in the same folder, so an empty path names the same file"
		cfg.SettingsPath = filepath.Join(dir, settingsFileName)
	}
	applied, err := cfg.OpenApplySettings(plugins.execution, plugins.preferences, res).Execute(ctx)
	if err != nil {
		// gomutants:disable-next-line RETURN_ZERO reason="openAndServe stops on the error and never reads the configuration returned with it"
		return cfg, err
	}
	container.LogSettingNotices(cfg, res, applied.Notices)
	return cfg.WithAppliedSettings(plugins.execution, plugins.preferences, res, applied), nil
}
