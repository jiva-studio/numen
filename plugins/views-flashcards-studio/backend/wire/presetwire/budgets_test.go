package presetwire

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/apitest"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// Every budget the schema names has a counterpart in the core. The conversion is
// keyed by the budget that closed a day and does not read the words a preset file
// contains. A value added to the schema fails here before it can be sent, and the
// window's table, which is keyed by the schema, is checked at the same time.
func TestEveryBudgetTheSchemaNamesIsOneTheCoreContains(t *testing.T) {
	target := map[api.BudgetName]review.BudgetName{
		api.BudgetNameUnspecified: review.ClosedNothing,
		api.BudgetNameMinutesADay: review.ClosedMinutes,
		api.BudgetNameNewADay:     review.ClosedNew,
		api.BudgetNameReviewsADay: review.ClosedReviews,
		api.BudgetNameByDate:      review.ClosedDate,
		api.BudgetNameBacklog:     review.ClosedBacklog,
		api.BudgetNamePaused:      review.ClosedPaused,
	}

	for _, named := range apitest.GetBudgetNameValues() {
		one, reply := target[named]
		if !reply {
			t.Errorf("the schema names %s and nothing in the core answers to it", named)
			continue
		}
		if got := ConvertBudgetToWire(one); got != named {
			t.Errorf("%q is sent as %s, want %s", one, got, named)
		}
	}
}

func TestTheBudgetsThatClosedADayTravelInTheOrderTheyWereNamed(t *testing.T) {
	got := ConvertBudgetsToWire(projection.BudgetNames{
		projection.ClosedNew, projection.ClosedReviews, projection.ClosedDate, projection.ClosedMinutes, projection.ClosedPaused,
	})
	want := []api.BudgetName{
		api.BudgetNameNewADay,
		api.BudgetNameReviewsADay,
		api.BudgetNameByDate,
		api.BudgetNameMinutesADay,
		api.BudgetNamePaused,
	}

	if !slices.Equal(got, want) {
		t.Errorf("the day was closed by %v, want %v", got, want)
	}
}
