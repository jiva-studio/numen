package settings_test

import (
	"testing"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
	"github.com/jiva-studio/numen/libs/core/kernel/usecase/settings"
)

func subscribeTo(feed chan []settingsdomain.Setting) settings.ChangeSubscriber {
	return func() (<-chan []settingsdomain.Setting, func()) { return feed, func() {} }
}

func TestTheSwitchOfAPluginIsTakenFromTheHostAndTheRestFromTheFile(t *testing.T) {
	stored, enabled := make(chan []settingsdomain.Setting, 1), make(chan []settingsdomain.Setting, 1)
	changes, stop := settings.NewWatchSettingChanges(subscribeTo(stored), subscribeTo(enabled)).Execute()
	defer stop()

	stored <- []settingsdomain.Setting{setting(`true`, "org.example.scans", "enabled"), setting(`3`, "org.example.scans", "depth")}
	if batch := <-changes; len(batch) != 1 || batch[0].JSON != "3" {
		t.Errorf("the batch of the file is %v, want the depth alone", batch)
	}
	enabled <- []settingsdomain.Setting{setting(`true`, "org.example.scans", "enabled")}
	if batch := <-changes; len(batch) != 1 || batch[0].JSON != "true" {
		t.Errorf("the batch of the host is %v, want the switch", batch)
	}
	stored <- []settingsdomain.Setting{setting(`null`, "org.example.scans", "enabled")}
	if batch := <-changes; len(batch) != 1 || batch[0].JSON != "null" {
		t.Errorf("the batch is %v, want the null of a plugin that is gone", batch)
	}
}

func TestAWatchThatStopsClosesItsChannel(t *testing.T) {
	changes, stop := settings.NewWatchSettingChanges(subscribeTo(make(chan []settingsdomain.Setting)), subscribeTo(make(chan []settingsdomain.Setting))).Execute()

	stop()
	stop()

	if batch, isOpen := <-changes; isOpen {
		t.Errorf("the channel delivered %v after the stop", batch)
	}
}

func TestWithoutAPluginHostEveryChangeIsOneOfTheFile(t *testing.T) {
	stored := make(chan []settingsdomain.Setting, 1)
	changes, stop := settings.NewWatchSettingChanges(subscribeTo(stored), nil).Execute()
	defer stop()

	stored <- []settingsdomain.Setting{setting(`true`, "org.example.scans", "enabled")}

	if batch := <-changes; len(batch) != 1 || batch[0].JSON != "true" {
		t.Errorf("the batch is %v, want the switch", batch)
	}
}
