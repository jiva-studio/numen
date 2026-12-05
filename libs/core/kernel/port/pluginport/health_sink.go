package pluginport

import "github.com/jiva-studio/numen/libs/core/kernel/domain/plugin"

// HealthSink takes the health items an adapter reports about a plugin it runs, and removes them again.
type HealthSink interface {
	Set(item plugin.HealthItem)
	Remove(pluginID, key string)
	// RemovePlugin removes every item of the plugin.
	RemovePlugin(pluginID string)
	// RemoveAll removes the items of every plugin.
	RemoveAll()
}
