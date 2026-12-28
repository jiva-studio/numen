package synctest

import (
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/internal/adapter/loops"
)

// NewWakes returns the wakes of a sync loop of the computer, as the plugin keeps them.
func (c *Computer) NewWakes() *loops.Wakes { return loops.NewWakes(c.Clock) }
