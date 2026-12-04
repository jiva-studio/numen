package editor_test

import (
	"context"
	"io"

	"github.com/jiva-studio/numen/libs/core/kernel/adapter/window/editor"
	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func openRegisteredWindow(cfg testInstallation, ctx context.Context, named string, out io.Writer) (*editor.Installation, error) {
	shown, err := getVaultToShow(cfg.Config, named)
	if err != nil {
		return nil, err
	}
	return cfg.OpenWindow(cfg.Execution, cfg.Preferences, cfg.Endpoints, cfg.Resources, ctx, container.WindowRequest{Vault: shown, Out: out})
}

func getVaultToShow(cfg container.Config, named string) (domain.Vault, error) {
	toShow, err := cfg.OpenVaultToShow()
	if err != nil {
		return domain.Vault{}, err
	}
	return toShow.Execute(named)
}

type testInstallation struct {
	container.Config
	Execution   *container.PluginExecution
	Preferences *container.PluginPreferences
	Endpoints   *container.PluginEndpoints
	*container.Resources
}

func newTestInstallation(c container.Config) testInstallation {
	execution, prefs, endpoints := container.PreparePluginHost(nil, nil, nil, c.SafeMode)
	return testInstallation{Config: c, Execution: execution, Preferences: prefs, Endpoints: endpoints, Resources: container.NewResources()}
}
