package today_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/todos/backend/usecase/today"
)

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }

func TestGetTodayReturnsTheDayOfTheClock(t *testing.T) {
	got := today.New(fixedClock{now: time.Date(2026, 11, 14, 23, 59, 0, 0, time.UTC)}).Execute()

	if got != "2026-11-14" {
		t.Fatalf("today = %q, want 2026-11-14", got)
	}
}
