package settings

import (
	"slices"
	"sync"

	settingsdomain "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// WatchSettingChanges follows the settings that change, whoever changes them: a write by a window,
// a plugin or the palette, and an edit of the file by hand. Whether a plugin is enabled is followed in the
// plugin host and not in the file, so a reader told of it finds the plugin served, or no longer served.
type WatchSettingChanges struct {
	subscribe ChangeSubscriber
	enabled   ChangeSubscriber
}

// NewWatchSettingChanges makes the use case over the changes of the file and the plugins the host switched on
// or off. enabled is nil where there is no plugin host, and then every change is one of the file.
func NewWatchSettingChanges(subscribe, enabled ChangeSubscriber) *WatchSettingChanges {
	return &WatchSettingChanges{subscribe: subscribe, enabled: enabled}
}

// Execute starts listening. Each batch holds the settings that changed together, named by their
// declared path, once. Calling the returned function stops the delivery.
func (u *WatchSettingChanges) Execute() (<-chan []settingsdomain.Setting, func()) {
	if u.enabled == nil {
		return u.subscribe()
	}
	enabled, stopEnabled := u.enabled()
	stored, stopStored := u.subscribe()
	changes := make(chan []settingsdomain.Setting)
	stopped := make(chan struct{})
	go mergeChanges(changes, stored, enabled, stopped)
	return changes, sync.OnceFunc(func() {
		close(stopped)
		stopStored()
		stopEnabled()
	})
}

func mergeChanges(changes chan<- []settingsdomain.Setting, stored, enabled <-chan []settingsdomain.Setting, stopped <-chan struct{}) {
	defer close(changes)
	for {
		var batch []settingsdomain.Setting
		var isOpen bool
		select {
		case <-stopped:
			return
		case batch, isOpen = <-stored:
			batch = slices.DeleteFunc(slices.Clone(batch), isPluginSwitch)
		case batch, isOpen = <-enabled:
		}
		if !isOpen {
			return
		}
		if len(batch) == 0 {
			continue
		}
		select {
		case <-stopped:
			return
		case changes <- batch:
		}
	}
}

// isPluginSwitch reports whether the entry switches a plugin on or off. The null of a plugin that is gone does not:
// the host announces nothing for it.
func isPluginSwitch(one settingsdomain.Setting) bool {
	return isEnabledEntry(one) && (one.JSON == "true" || one.JSON == "false")
}
