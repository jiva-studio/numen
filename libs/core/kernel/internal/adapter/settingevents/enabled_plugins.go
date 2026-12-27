package settingevents

import (
	"strconv"
	"sync"

	"github.com/jiva-studio/numen/libs/core/kernel/domain/settings"
)

// Feeds are the sources of the changes a window follows: the settings of the file, and the plugins the host switched on
// or off. Host is nil where there is no plugin host.
type Feeds struct {
	File *Events
	Host *EnabledPlugins
}

// EnabledPlugins notifies its readers that the plugin host has switched a plugin on or off.
type EnabledPlugins struct {
	mu          sync.Mutex
	subscribers map[*subscriber]struct{}
}

// NewEnabledPlugins returns the announcements of one plugin host, with no reader.
func NewEnabledPlugins() *EnabledPlugins {
	return &EnabledPlugins{subscribers: map[*subscriber]struct{}{}}
}

// Subscribe adds a reader. Each batch holds the enabled setting of one plugin. The returned function stops
// the delivery and closes the channel.
func (e *EnabledPlugins) Subscribe() (<-chan []settings.Setting, func()) {
	one := newSubscriber()
	e.mu.Lock()
	e.subscribers[one] = struct{}{}
	e.mu.Unlock()
	go one.deliver()

	return one.out, func() {
		one.once.Do(func() {
			close(one.leave)
			e.mu.Lock()
			delete(e.subscribers, one)
			e.mu.Unlock()
		})
	}
}

// AnnounceEnabled notifies every reader whether the host now has the plugin enabled.
func (e *EnabledPlugins) AnnounceEnabled(pluginID string, isEnabled bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for one := range e.subscribers {
		one.push([]settings.Setting{{Path: []string{pluginID, settings.HostFieldEnabled}, JSON: strconv.FormatBool(isEnabled)}})
	}
}
