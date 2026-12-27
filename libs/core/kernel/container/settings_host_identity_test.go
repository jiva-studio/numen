package container_test

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// A plugin host receives the setting changes once, however often the settings are applied
// to it and from whichever copy of the configuration: a write reaches the plugin once.
func TestAPluginHostIsSubscribedOncePerHost(t *testing.T) {
	t.Parallel()
	cfg, path, host := openInstallation(t, `{}`)
	cfg.SetSettings(t, container.DefaultSettings())
	copyOfConfig := cfg
	copyOfConfig.SetSettings(t, container.DefaultSettings())
	reader := listen(t, cfg)

	err := container.GetSettingsWriter(cfg)([]settings.Setting{{Path: []string{eventPlugin, "mode"}, JSON: `"b"`}})
	if err != nil {
		t.Fatal(err)
	}
	reader.await(t)
	reader.expectNothing(t)
	waitFor(t, func() bool { return len(host.listUpdates()) > 0 })
	settle(t, path, host, "z")

	if got := host.listUpdates(); !slices.Equal(got, []string{eventPlugin + ".mode", eventPlugin + ".mode"}) {
		t.Errorf("host updates = %v, want one update of %s.mode for the write and one for the edit after it", got, eventPlugin)
	}
}
