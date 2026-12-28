package container_test

import (
	"os"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/core/kernel/container"
	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

func TestTheLockFileNextToTheSettingsFileIsNoEvent(t *testing.T) {
	t.Parallel()
	cfg, path, _ := openInstallation(t, `{}`)
	reader := listen(t, cfg)

	if err := os.WriteFile(path+".lock", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path + ".lock"); err != nil {
		t.Fatal(err)
	}

	reader.expectNothing(t)
}

func TestTheLastOfSeveralQuickWritesOfTheFileArrivesAndNothingAfterIt(t *testing.T) {
	t.Parallel()
	cfg, path, _ := openInstallation(t, `{"app":{"appearance":{"textScale":1}}}`)
	reader := listen(t, cfg)
	write := func(scale string) {
		body := `{"app":{"appearance":{"textScale":` + scale + `}}}`
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	// A machine under load can pause within a write or between two for longer than the delay of the watch, and
	// the file is then read at that point too.
	expectLast := func(scale string) {
		batch := reader.await(t)
		for len(batch) == 1 && batch[0].JSON != scale {
			batch = reader.await(t)
		}
		expectChange(t, batch, []string{"app", "appearance", "textScale"}, scale)
	}

	write("1.1")
	expectLast("1.1")
	for _, scale := range []string{"1.2", "1.3", "1.4"} {
		write(scale)
	}

	expectLast("1.4")
	reader.expectNothing(t)
}

func TestTheFileIsWatchedAgainWhenAReaderSubscribesAfterTheLastOneLeft(t *testing.T) {
	t.Parallel()
	cfg, path, _ := openInstallation(t, `{"app":{"appearance":{"mode":"light"}}}`)
	_, stop := cfg.SubscribeSettingChanges()
	stop()
	reader := listen(t, cfg)

	if err := os.WriteFile(path, []byte(`{"app":{"appearance":{"mode":"dark"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	expectChange(t, reader.await(t), []string{"app", "appearance", "mode"}, `"dark"`)
}

// A plugin host that stops following the settings ends the watch of the file: a reader that subscribes later is
// measured against the file as it is then, so a save made while no one followed is no change to it.
func TestAPluginHostThatStopsFollowingTheSettingsEndsTheWatchOfTheFile(t *testing.T) {
	t.Parallel()
	cfg, path, _ := openInstallation(t, `{"app":{"appearance":{"mode":"light"}}}`)
	container.OpenStopFollowingSettings(cfg.Preferences, cfg.Resources).Execute()
	if err := os.WriteFile(path, []byte(`{"app":{"appearance":{"mode":"dark"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reader := listen(t, cfg)

	if err := os.WriteFile(path, []byte(`{"app":{"appearance":{"mode":"dark","textScale":1.2}}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	expectChange(t, reader.await(t), []string{"app", "appearance", "textScale"}, `1.2`)
}

func TestAWriteThatDisablesAPluginReachesThePluginHost(t *testing.T) {
	t.Parallel()
	cfg, _, host := openInstallation(t, `{}`)
	reader := listen(t, cfg)

	if err := container.GetSettingsWriter(cfg)([]settings.Setting{
		{Path: []string{eventPlugin, "enabled"}, JSON: `false`},
	}); err != nil {
		t.Fatal(err)
	}

	expectChange(t, reader.await(t), []string{eventPlugin, "enabled"}, `false`)
	waitFor(t, func() bool { return len(host.listUpdates()) > 0 })
	if got := host.listUpdates(); !slices.Equal(got, []string{eventPlugin + ".enabled"}) {
		t.Errorf("the plugin host received %v", got)
	}
}

func TestAPluginHostReceivesNoChangeAfterItIsUnsubscribed(t *testing.T) {
	t.Parallel()
	cfg, path, host := openInstallation(t, `{}`)
	container.UnsubscribeHost(cfg)
	reader := listen(t, cfg)

	if err := os.WriteFile(path, []byte(`{"`+eventPlugin+`":{"enabled":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	reader.await(t)

	if got := host.listUpdates(); len(got) != 0 {
		t.Errorf("the plugin host received %v after it was unsubscribed", got)
	}
}
