package calibrate_test

import (
	"fmt"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
)

func getMeasuredAt() time.Time {
	return time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
}

func newClock() *clocktest.Fake { return newFakeClock(getMeasuredAt()) }

func notePath(n int) string { return fmt.Sprintf("note-%d.md", n) }

func sum(counts []int) int {
	total := 0
	for _, count := range counts {
		total += count
	}
	return total
}

func abs(x float64) float64 {
	if x < 0 {
		return -x
	}
	return x
}

func newFakeClock(start time.Time) *clocktest.Fake {
	source := new(clocktest.Fake)
	source.Set(start)
	return source
}
