// Package today names the day the tools and the query functions compare due dates with.
package today

import (
	"time"

	"github.com/jiva-studio/numen/plugins/todos/backend/ports"
)

// GetToday names the day of the clock.
type GetToday struct {
	clock ports.Clock
}

// New returns the use case over the clock.
func New(clock ports.Clock) GetToday {
	return GetToday{clock: clock}
}

// Execute returns the day of the clock as a YYYY-MM-DD date.
func (u GetToday) Execute() string {
	return u.clock.Now().Format(time.DateOnly)
}
