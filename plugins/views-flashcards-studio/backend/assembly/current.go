package assembly

import (
	"sync/atomic"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// UseCases is everything the plugin does for a session of review, built for one day start.
type UseCases[P any] struct {
	Reviews   ReviewUseCases
	Schedules ScheduleUseCases[P]
	Counts    CountUseCases
	Day       review.Day
}

// Current holds the review use cases in force. The host can change the day a review begins at any
// time while calls run, and the use cases are built again for it; calls already running finish under
// the use cases they began under.
type Current[P any] struct {
	createUseCases func(day review.Day) *UseCases[P]
	active         atomic.Pointer[UseCases[P]]
	zone           *time.Location
}

// NewCurrent builds the review use cases from the config, the formats of the logs and the caches, and the presets newPresets makes, and
// holds them.
func NewCurrent[P any](cfg Config, schedulesFormat ports.SchedulesFormat, countsFormat ports.CountsFormat, newPresets NewPresets[P]) *Current[P] {
	createUseCases := func(day review.Day) *UseCases[P] {
		next := cfg
		next.Day = day
		reviews, schedules, counts := NewUseCases(next, schedulesFormat, countsFormat, newPresets)
		return &UseCases[P]{Reviews: reviews, Schedules: schedules, Counts: counts, Day: day}
	}
	c := &Current[P]{createUseCases: createUseCases, active: atomic.Pointer[UseCases[P]]{}, zone: cfg.Day.In}
	c.active.Store(createUseCases(cfg.Day))
	return c
}

// Get returns the review use cases in force.
func (c *Current[P]) Get() *UseCases[P] { return c.active.Load() }

// SetDayStart builds the review use cases again with the time past midnight at which a day of review begins.
func (c *Current[P]) SetDayStart(starts time.Duration) {
	c.active.Store(c.createUseCases(review.Day{Starts: starts, In: c.zone}))
}
