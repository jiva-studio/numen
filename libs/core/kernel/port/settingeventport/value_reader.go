package settingeventport

import "github.com/jiva-studio/numen/libs/core/kernel/domain/settings"

// ValueReader reads the settings the changes are measured against.
type ValueReader interface {
	// Read returns the values in force.
	Read() (settings.Values, error)
	// GetInitial returns the values to start from when Read fails.
	GetInitial() settings.Values
}
