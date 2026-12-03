package flashcards_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func TestGetDayNameNamesTheDayTheClockIsIn(t *testing.T) {
	day := review.Day{Starts: 4 * time.Hour, In: time.UTC}
	clock := newFakeClock(time.Date(2026, 4, 6, 3, 0, 0, 0, time.UTC))

	got := flashcards.NewGetDayName(day, clock).Execute()

	if want := day.GetName(time.Date(2026, 4, 5, 12, 0, 0, 0, time.UTC)); got != want {
		t.Fatalf("day name = %q, want %q", got, want)
	}
}
