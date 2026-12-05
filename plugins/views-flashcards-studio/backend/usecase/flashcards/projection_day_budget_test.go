package flashcards_test

import (
	"math"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// Under a retention goal, both new card and review budgets apply simultaneously.
func TestADayTwoBudgetsClosedNamesBoth(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 1}
	pos := makeOverdueCards(delta, now, 30)

	for _, one := range []struct {
		what        string
		new, review int
		want        projection.BudgetNames
	}{
		{
			what: "both counts spent", new: 12, review: 5,
			want: projection.BudgetNames{projection.ClosedNew, projection.ClosedReviews},
		},
		{
			what: "the reviews over", new: 12, review: 500,
			want: projection.BudgetNames{projection.ClosedNew},
		},
		{
			what: "the new cards over", new: 500, review: 5,
			want: projection.BudgetNames{projection.ClosedReviews},
		},
		{
			what: "both over", new: 500, review: 500,
			want: nil,
		},
	} {
		p := review.Preset{
			Goal: review.GoalRetention, NewADay: one.new, ReviewsADay: one.review,
		}
		got := runProjection(t, run, now, p, pos, 20)

		if !slices.Equal(got.Closed[0], one.want) {
			t.Errorf("%s: the day closed on %v, want %v", one.what, got.Closed[0], one.want)
		}
	}
}

// The pace of a date divides the material by days of review, in one unit. The days available
// count each day by the share of the load it carries, and the days a review card needs count
// days of review. A week at half the load has half a week of capacity and needs as many days of
// review as any other, so the second is weighted by the shares of the days it takes.
func TestProjection_LightWeekPaceDividesByRemainingCapacity(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	delta := review.NewFSRS()
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 29).Truncate(24*time.Hour)
	p.Rule, p.Interval, p.IsEvenLoad = review.RuleInterval, 21, false
	p.Load = map[time.Weekday]int{}
	for day := time.Sunday; day <= time.Saturday; day++ {
		p.Load[day] = 50
	}

	full := review.NewDefaultPreset()
	full.Goal, full.By = p.Goal, p.By
	full.Rule, full.Interval, full.IsEvenLoad = p.Rule, p.Interval, p.IsEvenLoad

	for _, out := range []int{29, 45, 60} {
		p.By = now.AddDate(0, 0, out).Truncate(24 * time.Hour)
		full.By = p.By
		light := getDaysToLearn(delta, getAheadDay(), p, now)
		whole := getDaysToLearn(delta, getAheadDay(), full, now)

		pos := p.GetAllowance(getAheadDay(), now, review.Spent{}, 500, light).Keeps.New
		was := full.GetAllowance(getAheadDay(), now, review.Spent{}, 500, whole).Keeps.New
		if pos > was {
			t.Errorf("%d days out, a week at half the load begins %d review cards "+
				"a day and a whole week begins %d", out, pos, was)
		}
	}
}

func allForgotten(review.Schedule, time.Time) float64 { return 0 }

// A day counting showings spends a slot on every showing, and a day counting cards charges a
// review card once and presents it again at no cost. Nothing is recalled here, so every card the
// day presents falls back into it: showings answer as many showings as the budget holds, cards
// answer that many review cards, each presented until the day stops asking it.
func TestADayCountingShowingsSpendsASlotOnEveryShowing(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 1, Recalls: allForgotten,
	}
	pos := makeOverdueCards(delta, now, 40)
	reviews := 6

	for _, one := range []struct {
		counts review.BudgetUnit
		want   int
	}{
		{review.BudgetUnitShows, reviews},
		{review.BudgetUnitCards, reviews * projection.MostShowings},
	} {
		p := review.Preset{
			Goal: review.GoalRetention, NewADay: 0, ReviewsADay: reviews, Counts: one.counts,
		}
		if got := runProjection(t, run, now, p, pos, 0).Load[0]; got != one.want {
			t.Errorf("counting in %s the day gave %d showings, want %d", one.counts, got, one.want)
		}
	}
}

// What a day's budget is spent on is read where a count closes the day, and only a goal of
// retention keeps one on each side. A goal of minutes is closed by the clock, and the minutes go
// on every showing at either counting. A goal of a date is closed by the count of cards it has to
// begin, and every showing after the first is a review, which that goal holds to nothing. So the
// counting shortens the day under retention and decides nothing under the other two.
func TestWhatADaysBudgetIsSpentOnIsReadBelowEachGoal(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 60)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 30}
	newADay, reviewsADay := 10, 40

	for _, one := range []struct {
		goal    review.Goal
		isBound bool
	}{
		{review.GoalMinutes, false},
		{review.GoalRetention, true},
		{review.GoalDate, false},
	} {
		p := review.Preset{
			Goal: one.goal, MinutesADay: 20, NewADay: newADay, ReviewsADay: reviewsADay,
			Retention: 0.9, Rule: review.RuleInterval, Interval: 21,
		}
		if one.goal == review.GoalDate {
			p.By = now.AddDate(0, 0, 40).Truncate(24 * time.Hour)
		}

		p.Counts = review.BudgetUnitCards
		cards := runProjection(t, run, now, p, pos, 40).Load[0]
		p.Counts = review.BudgetUnitShows
		shows := runProjection(t, run, now, p, pos, 40).Load[0]

		if !one.isBound {
			if shows != cards {
				t.Errorf("under %s the day gave %d showings counting showings and %d "+
					"counting cards, and no count closes that day", one.goal, shows, cards)
			}
			continue
		}
		// Every showing is charged, so the day ends when both counts are reached, and
		// a day counting cards presents more cards on the same budget.
		if want := newADay + reviewsADay; shows != want {
			t.Errorf("under %s the day gave %d showings counting showings, want %d",
				one.goal, shows, want)
		}
		if shows >= cards {
			t.Errorf("under %s the day gave %d showings counting showings and %d "+
				"counting cards", one.goal, shows, cards)
		}
	}
}

// A card begun today is put into memory over minutes, so the step that sends it
// away in days falls in the day it was begun and not the day after.
func TestANewCardsLearningStepFallsInTheDayItWasBegun(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 2}
	p := review.Preset{
		Goal: review.GoalRetention, NewADay: 1, ReviewsADay: 9999,
	}

	got := runProjection(t, run, now, p, nil, 1)
	if got.Load[0] != 2 {
		t.Errorf("the day the card was begun gave %d showings, want 2", got.Load[0])
	}
	if got.Load[1] != 0 {
		t.Errorf("the day after gave %d showings, and the card was settled in the "+
			"day it was begun", got.Load[1])
	}
}

// A card the day answers into minutes falls due again before the day ends,
// and the day presents it again.
func TestProjection_ReanswersLapsedCardWithinDay(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 1,
		Recalls: allForgotten,
	}
	p := review.Preset{Goal: review.GoalRetention, NewADay: 0, ReviewsADay: 9999}

	reviewCard, one := makeSentAway("lapsing", now, 30, 1, 2)
	got := runProjection(t, run, now, p, map[review.CardID]review.Schedule{reviewCard: one}, 0)
	if got.Load[0] <= 1 {
		t.Errorf("a day that forgot its one card gave it %d showings, and a card "+
			"answered into minutes comes round again in the day", got.Load[0])
	}
}

// A day presents one review card at most MostShowings times. A card that keeps
// landing back in the day it was answered in is dropped, and the next day
// picks it up.
func TestADayAsksOneReviewCardNoMoreThanMostShowings(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 2,
		Recalls: allForgotten,
	}
	// A budget that never binds, so nothing but the cap stops the day.
	p := review.Preset{Goal: review.GoalRetention, NewADay: 0, ReviewsADay: 9999}

	reviewCard, one := makeSentAway("looping", now, 30, 1, 2)
	got := runProjection(t, run, now, p, map[review.CardID]review.Schedule{reviewCard: one}, 0)
	if got.Load[0] != projection.MostShowings {
		t.Errorf("the day gave one review card %d showings, want %d",
			got.Load[0], projection.MostShowings)
	}
	if got.Load[1] != projection.MostShowings {
		t.Errorf("the day after gave the card it picked up %d showings, want %d",
			got.Load[1], projection.MostShowings)
	}
}

// A budget that never binds gets through the same material at either counting:
// what a day is spent on decides nothing where nothing closes the day.
func TestABudgetThatNeverBindsGetsThroughTheSameAtEitherCounting(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 40)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 20}

	p := review.Preset{Goal: review.GoalRetention, NewADay: 9999, ReviewsADay: 9999}
	p.Counts = review.BudgetUnitCards
	cards := runProjection(t, run, now, p, pos, 20)
	p.Counts = review.BudgetUnitShows
	shows := runProjection(t, run, now, p, pos, 20)

	if !slices.Equal(cards.Load, shows.Load) {
		t.Errorf("counting cards the days carried %v, and counting showings %v",
			cards.Load, shows.Load)
	}
}

func TestADeckOfNothingProjectsNothingAtEitherCounting(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 10,
	}

	for _, counts := range []review.BudgetUnit{review.BudgetUnitCards, review.BudgetUnitShows} {
		p := review.Preset{
			Goal: review.GoalRetention, NewADay: 10, ReviewsADay: 40, Counts: counts,
		}
		got := runProjection(t, run, now, p, nil, 0)
		if got.Answered != 0 || got.ReviewCards != 0 {
			t.Errorf("counting in %s a deck of nothing answered %d over %d review cards",
				counts, got.Answered, got.ReviewCards)
		}
	}
}

// A day's showings and its review cards are two counts, and they differ by
// the cards the day presents again.
//
// The load a caller reads is counted in review cards: a card presented twice in a
// day is one card, and the second showing costs time and not another card.
func TestADaysShowingsAndItsReviewCardsAreTwoCounts(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 3,
	}
	// A budget that never binds, so the day presents everything it has.
	p := review.Preset{Goal: review.GoalRetention, NewADay: 1, ReviewsADay: 9999}

	got := runProjection(t, run, now, p, nil, 1)
	if got.Load[0] != 2 || got.Reviewed[0] != 1 {
		t.Errorf("the day gave %d showings of %d review cards, want 2 of 1",
			got.Load[0], got.Reviewed[0])
	}
	if got.Answered != 2 {
		t.Errorf("the run gave %d showings, want 2", got.Answered)
	}
	// One review card over three days of review, two of which the preset admitted
	// nothing to ask on.
	if want := 1.0 / 3.0; math.Abs(got.ReviewsADay-want) > 1e-9 {
		t.Errorf("the daily load is %v review cards, want %v", got.ReviewsADay, want)
	}
}

// A review card begun on any day of the week is learned in the days of review
// the preset is paced by, so a week with a light day reports daysToLearn as
// slowly as its slowest day and the same figure whichever day it is requested on.
func TestAWeekLearnsAsSlowlyAsItsSlowestDay(t *testing.T) {
	delta := review.NewFSRS()
	p := review.NewDefaultPreset()
	p.Rule, p.Interval = review.RuleInterval, 21
	p.Load = map[time.Weekday]int{time.Saturday: 0, time.Sunday: 0}

	from := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	want := getDaysToLearn(delta, getAheadDay(), p, from)
	for i := 1; i < 7; i++ {
		on := from.AddDate(0, 0, i)
		if got := getDaysToLearn(delta, getAheadDay(), p, on); got != want {
			t.Errorf("a week daysToLearn in %d days of review asked on a %s and %d asked on a %s",
				got, on.Weekday(), want, from.Weekday())
		}
	}
}

// An even load moves reviews to the lighter neighboring days, so the busiest
// day of a week is closer to its lightest.
func TestAnEvenLoadEvensTheDaysOut(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 600)
	// No budget binds, so a day carries what falls on it and what is compared is
	// where the reviews fall.
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 60}
	p := review.Preset{Goal: review.GoalRetention, ReviewsADay: 9999}

	lumpy := runProjection(t, run, now, p, pos, 0)
	p.IsEvenLoad = true
	even := runProjection(t, run, now, p, pos, 0)

	// The first week pays down the backlog, which equals the backlog remaining
	// after the answers already given.
	if got := getWidestWeek(lumpy.Load[7:]); got != 120 {
		t.Errorf("a load left alone spread its widest week over %d answers, want 120", got)
	}
	if got := getWidestWeek(even.Load[7:]); got != 30 {
		t.Errorf("an even load spread its widest week over %d answers, want 30", got)
	}
}

func getWidestWeek(load []int) int {
	out := 0
	for i := 0; i+7 <= len(load); i++ {
		week := load[i : i+7]
		out = max(out, slices.Max(week)-slices.Min(week))
	}
	return out
}
