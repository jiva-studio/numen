package relevance_test

import (
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock/clocktest"
	"github.com/jiva-studio/numen/plugins/tools-search-relevance/backend/internal/testsupport"
)

const (
	modelName   = testsupport.ModelName
	modelRecipe = testsupport.ModelRecipe
)

func getMeasuredAt() time.Time {
	return time.Date(2026, 10, 29, 12, 0, 0, 0, time.UTC)
}

func newClock() *clocktest.Fake { return newFakeClock(getMeasuredAt()) }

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
