package container_test

import (
	"context"
	"strconv"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func watchWindow(t *testing.T, cfg container.TestInstallation) listener {
	t.Helper()
	changes, stop := cfg.OpenWatchSettings().Execute()
	t.Cleanup(stop)
	return listener{changes: changes}
}

func writePluginSetting(t *testing.T, cfg container.TestInstallation, key, json string) {
	t.Helper()
	if err := container.GetSettingsWriter(cfg)([]settings.Setting{{Path: []string{eventPlugin, key}, JSON: json}}); err != nil {
		t.Fatal(err)
	}
}

// The host of this installation is held before it applies the switch, as a host still stopping the plugin for the switch
// before. A window loads the files of a plugin when it receives that the plugin is on, so it must receive it after the host
// serves them; the other settings do not wait for the host.
func TestAWindowReceivesTheSwitchOfAPluginAfterTheHostAppliedIt(t *testing.T) {
	t.Parallel()
	for _, isEnabled := range []bool{true, false} {
		t.Run("enabled "+strconv.FormatBool(isEnabled), func(t *testing.T) {
			t.Parallel()
			cfg, _, host := openInstallation(t, `{}`)
			window := watchWindow(t, cfg)
			if isEnabled {
				writePluginSetting(t, cfg, settings.HostFieldEnabled, "false")
				expectChange(t, window.await(t), []string{eventPlugin, settings.HostFieldEnabled}, "false")
			}
			released := make(chan struct{})
			apply := host.apply
			host.apply = func(ctx context.Context, pluginID, key string, value any) error {
				<-released
				return apply(ctx, pluginID, key, value)
			}

			writePluginSetting(t, cfg, settings.HostFieldEnabled, strconv.FormatBool(isEnabled))
			writePluginSetting(t, cfg, "mode", `"b"`)

			expectChange(t, window.await(t), []string{eventPlugin, "mode"}, `"b"`)
			close(released)
			expectChange(t, window.await(t), []string{eventPlugin, settings.HostFieldEnabled}, strconv.FormatBool(isEnabled))
			if _, isServed := cfg.Execution.Runtime.Resolver.GetPlugin(eventPlugin); isServed != isEnabled {
				t.Errorf("the plugin is served = %v when the window receives that it is %v", isServed, isEnabled)
			}
		})
	}
}
