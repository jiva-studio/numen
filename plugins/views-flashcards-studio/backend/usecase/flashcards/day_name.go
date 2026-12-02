package flashcards

import (
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/ports"
)

// GetDayName names the day of review that the clock is in.
type GetDayName struct {
	day review.Day
	now ports.Clock
}

// NewGetDayName returns the use case that names the day of review now falls in.
func NewGetDayName(day review.Day, now ports.Clock) GetDayName {
	return GetDayName{day: day, now: now}
}

// Execute returns the name of the current day of review.
func (u GetDayName) Execute() string {
	return u.day.GetName(u.now.Now())
}
