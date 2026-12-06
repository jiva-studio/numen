package flashcards_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// A projection reports the returning share for the requested days only and holds no value for
// any other day. Days not requested are not computed, and the values of the requested days do
// not depend on which days were requested.
func TestProjection_ReturningShareForRequestedDays(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 40)

	// Both rules: one carries the count from day to day and scans the material
	// only for the requested days; the other scans it every day.
	interval, recall := review.NewDefaultPreset(), review.NewDefaultPreset()
	recall.Rule, recall.Retention = review.RuleRetention, 0.9
	for name, p := range map[string]review.Preset{
		"an interval": interval, "a chance of recall": recall,
	} {
		run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 10}
		whole := run
		whole.Retains = everyDay(10)
		run.Retains = []int{2, 7}

		some, all := runProjection(t, run, now, p, pos, 5), runProjection(t, whole, now, p, pos, 5)
		for day := range 10 {
			share, answers := some.Retained.GetShare(day)
			if answers != (day == 2 || day == 7) {
				t.Errorf("under %s day %d answers %v with %v", name, day, answers, share)
			}
			if !answers {
				continue
			}
			if want, _ := all.Retained.GetShare(day); share != want {
				t.Errorf("under %s day %d leaves %v of the material in the head, and a run "+
					"asked for every day leaves %v", name, day, share, want)
			}
		}
		// A day outside the run is a day it never covered.
		if share, answers := some.Retained.GetShare(10); answers {
			t.Errorf("under %s a run of ten days answers for day 10 with %v", name, share)
		}
	}
}

// A preset scheduling nothing answers nothing inside a projection.
func TestProjection_ReturnsNoAnswersForNonSchedulingPreset(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeOverdueCards(delta, now, 12)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 5}
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, -1)

	got := runProjection(t, run, now, p, pos, 0)
	if got.Answered != 0 {
		t.Errorf("a preset aiming at a day behind us answered %d review cards", got.Answered)
	}
	for day, load := range got.Load {
		if load != 0 {
			t.Errorf("day %d answered %d review cards", day, load)
		}
		if got.Admitted[day] {
			t.Errorf("day %d was admitted", day)
		}
		if !got.Closed[day].Has(projection.ClosedPaused) {
			t.Errorf("day %d was closed by %v, want the pause", day, got.Closed[day])
		}
	}
	if got.CountAdmitted() != 0 {
		t.Errorf("%d days of the run were admitted", got.CountAdmitted())
	}
}

// The load a run reports is over the days the preset admitted, and a day it did
// not admit takes no part in either figure.
func TestTheLoadOfARunIsOverTheDaysAdmitted(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 600)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 14}
	p := review.Preset{
		Goal: review.GoalRetention, ReviewsADay: 40,
		Load: map[time.Weekday]int{time.Sunday: 0},
	}

	got := runProjection(t, run, now, p, pos, 0)
	// A fortnight from this day holds two Sundays, so twelve of its days are
	// days of review.
	if got.CountAdmitted() != 12 {
		t.Fatalf("a fortnight with the Sundays at nothing admitted %d days", got.CountAdmitted())
	}
	reply := 0
	var elapsed time.Duration
	for day := range got.Load {
		reply += got.Load[day]
		elapsed += got.Spent[day]
	}
	if want := float64(reply) / 12; got.ReviewsADay != want {
		t.Errorf("%d answers over twelve days of review are %v a day, want %v",
			reply, got.ReviewsADay, want)
	}
	if want := elapsed.Minutes() / 12; got.MinutesADay != want {
		t.Errorf("%v over twelve days of review is %v minutes a day, want %v",
			elapsed, got.MinutesADay, want)
	}
}

// A review card is overdue when its due day has passed and it was not answered
// on that day. A card falling due later in the current day is not overdue, and
// a card that has never been answered is not overdue.
func TestWhatExistsOverdue(t *testing.T) {
	day := review.Day{Starts: review.DayStartTime, In: time.UTC}
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	open := day.GetEnd(now).AddDate(0, 0, -1)
	reply := func(name string, since, due int) (review.CardID, review.Schedule) {
		return review.CardID{Card: name, Template: "Say it"}, review.Schedule{
			Last: open.AddDate(0, 0, -since), Due: open.AddDate(0, 0, due),
			Reps: 3, Stability: 20, Difficulty: 5, Phase: 2,
		}
	}
	late, lateAt := reply("late", 10, -1)
	soon, soonAt := reply("soon", 4, 0)
	soonAt.Due = now.Add(6 * time.Hour)
	unbegun := review.CardID{Card: "unbegun", Template: "Say it"}

	pos := map[review.CardID]review.Schedule{
		late: lateAt, soon: soonAt, unbegun: {},
	}
	if got := countOverdue(day, pos, now); got != 1 {
		t.Errorf("%d review cards stand overdue, want the one due yesterday", got)
	}

	// A run that starts with nothing overdue has nothing to clear, and a run with
	// no answers never clears.
	run := reviewRun{By: review.NewFSRS(), Day: day, Cost: review.GetDefaultCost(), Days: 3}
	p := review.Preset{Goal: review.GoalRetention}
	schedules := map[review.CardID]review.Schedule{soon: soonAt, unbegun: {}}
	if got := runProjection(t, run, now, p, schedules, 0).Clears; got != 0 {
		t.Errorf("a run with nothing overdue clears in %d days, want none", got)
	}
	if got := runProjection(t, run, now, p, pos, 0).Clears; got != projection.NeverClears {
		t.Errorf("a run nobody answers clears in %d days", got)
	}
}

// A day answers the longest-waiting review cards first and leaves the rest of the overdue pile
// unanswered. The same day run again with only those two cards overdue gives every figure equal
// to the first run, so the day answered the two oldest of the five.
func TestADayAnswersTheReviewCardsWaitingLongest(t *testing.T) {
	day := review.Day{Starts: review.DayStartTime, In: time.UTC}
	now := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	open := day.GetEnd(now).AddDate(0, 0, -1)
	reviewCard := func(name string, since, due int) (review.CardID, review.Schedule) {
		return review.CardID{Card: name, Template: "Say it"}, review.Schedule{
			Last: open.AddDate(0, 0, -since), Due: open.AddDate(0, 0, due),
			Reps: 3, Stability: 20, Difficulty: 5, Phase: 2,
		}
	}
	// The two waiting longest were answered most recently, so the order the day
	// takes them in is the order of the days they came round on.
	first, firstAt := reviewCard("first", 10, -9)
	second, secondAt := reviewCard("second", 11, -8)
	third, thirdAt := reviewCard("third", 100, -3)
	fourth, fourthAt := reviewCard("fourth", 101, -2)
	fifth, fifthAt := reviewCard("fifth", 102, -1)

	run := reviewRun{
		By: review.NewFSRS(), Day: day, Cost: review.GetDefaultCost(), Days: 1, Retains: []int{0},
	}
	p := review.Preset{Goal: review.GoalRetention, ReviewsADay: 2}

	got := runProjection(t, run, now, p, map[review.CardID]review.Schedule{
		first: firstAt, second: secondAt, third: thirdAt, fourth: fourthAt, fifth: fifthAt,
	}, 0)
	if got.Load[0] != 2 {
		t.Fatalf("a day of two reviews answered %d review cards", got.Load[0])
	}
	if got.Backlog[0] != 3 {
		t.Errorf("the day left %d review cards standing, want the other three", got.Backlog[0])
	}

	// The same five review cards, with the three the day did not reach due on
	// the following days.
	thirdAt.Due, fourthAt.Due, fifthAt.Due =
		open.AddDate(0, 0, 1), open.AddDate(0, 0, 2), open.AddDate(0, 0, 3)
	want := runProjection(t, run, now, p, map[review.CardID]review.Schedule{
		first: firstAt, second: secondAt, third: thirdAt, fourth: fourthAt, fifth: fifthAt,
	}, 0)
	if want.Load[0] != 2 || want.Backlog[0] != 0 {
		t.Fatalf("the two oldest of the day answered %d and left %d standing",
			want.Load[0], want.Backlog[0])
	}
	one, _ := got.Retained.GetShare(0)
	other, _ := want.Retained.GetShare(0)
	if one != other {
		t.Errorf("the day left %v of the material in the head, and answering the two oldest leaves %v",
			one, other)
	}
}

// A rule no review card can reach by the day the preset aims at is handed the whole material at
// once, and every review card is counted as out of reach. A pace spreads a material over the
// days it has; where no day leaves time to learn a card, trickling it out gains nothing.
func TestAPaceForARuleNoCardCanReach(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 10}
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 5)
	p.Rule, p.Interval = review.RuleInterval, 365

	got := runProjection(t, run, now, p, nil, 30)
	if got.ReviewCards != 30 || got.Short != 30 {
		t.Errorf("%d review cards of %d are out of reach of a year in five days",
			got.Short, got.ReviewCards)
	}
	// The whole material is begun in the first day, so the day after it is
	// handed nothing.
	if got.Seen != 30 || got.Load[1] != 0 {
		t.Errorf("the first day began %d of the thirty review cards, and the day "+
			"after it was handed %d showings", got.Seen, got.Load[1])
	}
}

// A preset with nothing to schedule is through its material and has learned it,
// on every day of a run.
func TestAPresetWithNoMaterialIsThroughIt(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 5,
	}

	got := runProjection(t, run, now, review.NewDefaultPreset(), nil, 0)
	if got.ReviewCards != 0 || got.Answered != 0 {
		t.Fatalf("a preset of no review cards holds %d and answered %d", got.ReviewCards, got.Answered)
	}
	if got.Learns != 0 || got.Clears != 0 {
		t.Errorf("a preset of no review cards learns its material in %d days and clears in %d",
			got.Learns, got.Clears)
	}
	for day, dayProj := range got.Through {
		if dayProj != 1 {
			t.Errorf("day %d: got Through = %v, want 1.0", day, dayProj)
		}
	}
}

// A projection walks day after day, and a caller that has given up on it is
// answered with what it gave up on.
func TestAProjectionAnswersTheCallersCancellation(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()

	run := reviewRun{By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost()}
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}
	if _, err := run.Run(ctx, getTestEpoch(), p, nil, 30); !errors.Is(err, context.Canceled) {
		t.Errorf("a canceled projection said %v", err)
	}
}

func getAheadDay() review.Day {
	return review.Day{Starts: review.DayStartTime, In: time.Local}
}

func getDayStart(pos time.Time) time.Time { return getAheadDay().GetEnd(pos).AddDate(0, 0, -1) }

func runProjection(
	t *testing.T, run reviewRun, now time.Time, p review.Preset,
	pos map[review.CardID]review.Schedule, unbegunCount int,
) projection.Projection {
	t.Helper()
	out, err := run.Run(t.Context(), now, p, pos, unbegunCount)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func everyDay(days int) []int {
	out := make([]int, days)
	for i := range out {
		out[i] = i
	}
	return out
}

func makeLearnedCards(
	delta review.Scheduler, pos time.Time, reviewCards int,
) map[review.CardID]review.Schedule {
	out := make(map[review.CardID]review.Schedule, reviewCards)
	for i := range reviewCards {
		c := review.Schedule{}
		when := pos.AddDate(0, 0, -60)
		for step := 0; step <= i%5; step++ {
			c = delta.Next(c, when, review.Good)
			when = c.Due
		}
		out[review.CardID{Card: fmt.Sprintf("card%06d", i), Template: "Recognize"}] = c
	}
	return out
}
