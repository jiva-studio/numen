package plugin

import "time"

// Failure is a plugin the host suspends after it failed to start, and why. Reason is the key of a sentence of
// the core.
type Failure struct {
	PluginID string
	Name     string
	Reason   string
	Detail   string
	At       time.Time
}
