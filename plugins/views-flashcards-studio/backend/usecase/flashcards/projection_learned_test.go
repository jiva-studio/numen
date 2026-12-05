package flashcards_test

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// The learned count is evaluated under the rule the preset names, and each
// rule reads its own value: an interval rule of 21 days counts a card with a
// 40-day interval and not one with a 5-day interval, and a recall rule of
// 0.9 counts a card answered yesterday and not one answered two hundred days
// ago.
func TestWhatExistsLearnedToday(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 1,
	}

	pos := make(map[review.CardID]review.Schedule)
	for _, one := range []struct {
		name        string
		since, away int
		stability   float64
	}{
		{"long", 30, 40, 60},
		{"faded", 200, 30, 10},
		{"short", 2, 5, 5},
		{"brief", 1, 3, 3},
	} {
		reviewCard, schedule := makeSentAway(one.name, now, one.since, one.away, one.stability)
		pos[reviewCard] = schedule
	}

	for _, one := range []struct {
		rule      review.LearnedRule
		interval  int
		retention float64
		learned   int
	}{
		// Sent away for 21 days or longer: the long one and the faded one.
		{review.RuleInterval, 21, 0.9, 2},
		// And for 45 or longer: none of them, where 40 still learns the long
		// one.
		{review.RuleInterval, 45, 0.9, 0},
		{review.RuleInterval, 40, 0.9, 1},
		// Recalled today with a chance of nine in ten: everything but the faded
		// one, whose answer is two hundred days behind a stability of ten.
		{review.RuleRetention, 21, 0.9, 3},
		// A harder target turns away the one sent furthest away, and a harder
		// one still turns away every one of them.
		{review.RuleRetention, 21, 0.95, 2},
		{review.RuleRetention, 21, 0.99, 0},
	} {
		p := review.NewDefaultPreset()
		p.Goal, p.ReviewsADay, p.NewADay = review.GoalRetention, 9999, 0
		p.Rule, p.Interval, p.Retention = one.rule, one.interval, one.retention

		if got := runProjection(t, run, now, p, pos, 0).Learned; got != one.learned {
			t.Errorf("under %s at %d days and %v, %d review cards stand learned, want %d",
				one.rule, one.interval, one.retention, got, one.learned)
		}
	}
}

// A review card whose chance of recall equals the target is learned.
func TestACardAtTheTargetExactlyIsLearned(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	p := review.NewDefaultPreset()
	p.Rule, p.Retention = review.RuleRetention, 0.9
	// A stability at which the chance of recall a day on is the target itself.
	away := 24 * time.Hour
	stability := 1.0
	for range 200 {
		if review.Recall(away, stability) >= p.Retention {
			break
		}
		stability *= 1.1
	}
	c := review.Schedule{
		Last: now.Add(-away), Due: now, Reps: 3, Stability: stability, Difficulty: 5, Phase: 2,
	}
	if !p.IsLearned(c, now) {
		t.Errorf("got IsLearned = false for recall %v, want true (target %v)",
			review.Recall(away, stability), p.Retention)
	}
	// And a target above at its current position does not learn it.
	tighter := p
	tighter.Retention = 0.99
	if tighter.IsLearned(c, now) {
		t.Errorf("a review card recalled with a chance of %v is learned at a target of %v",
			review.Recall(away, stability), tighter.Retention)
	}
}

// The day every review card is learned is a day of the projection, and a horizon
// that ends with one of them still to learn names no day at all.
func TestTheDayEveryCardIsLearned(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 40)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 365}
	p := review.NewDefaultPreset()
	p.Goal, p.ReviewsADay, p.NewADay = review.GoalRetention, 9999, 50
	p.Rule, p.Interval = review.RuleInterval, 21

	// Forty review cards answered a few times each, and a year to carry them all
	// past an interval of 21 days.
	got := runProjection(t, run, now, p, pos, 0)
	if got.Learns == projection.NeverLearns || got.Learns > got.Days {
		t.Errorf("a year of review learns the whole material in %d days", got.Learns)
	}
	if got.Learned == got.ReviewCards {
		t.Fatalf("the vault opens with all %d review cards learned", got.ReviewCards)
	}
	if got.Learns == 0 {
		t.Error("a vault with something still to learn was learned in no days")
	}

	// The same cards, and five thousand unbegun at fifty a day: the material
	// exceeds the sixty-day horizon, and no learned day is reported.
	shorter := run
	shorter.Days = 60
	crowded := runProjection(t, shorter, now, p, pos, 5000)
	if crowded.Learns != projection.NeverLearns {
		t.Errorf("a material of %d review cards was learned in %d days",
			crowded.ReviewCards, crowded.Learns)
	}
}

func TestAMaterialAlreadyLearnedIsLearnedInNoDays(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 30,
	}
	reviewCard, schedule := makeSentAway("long", now, 30, 40, 60)
	p := review.NewDefaultPreset()
	p.Rule, p.Interval = review.RuleInterval, 21

	got := runProjection(t, run, now, p, map[review.CardID]review.Schedule{reviewCard: schedule}, 0)
	if got.Learned != 1 || got.Learns != 0 {
		t.Errorf("got Learned = %d, Learns = %d; want Learned = 1, Learns = 0",
			got.Learned, got.Learns)
	}
}

// A date is paced by the rule the preset counts by.
//
// A review card that has to be sent away for three weeks is begun three weeks
// before the day it is wanted for; one that has only to be recalled on that day
// is begun on it. The same material and the same date are two paces.
func TestADateIsPacedByTheRuleItCountsBy(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 40,
	}

	// A hundred unbegun review cards and a month to learn them in.
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 30)
	p.Rule, p.Interval = review.RuleInterval, 21
	retentionPreset := p
	retentionPreset.Rule = review.RuleRetention

	tight := runProjection(t, run, now, p, nil, 100)
	soft := runProjection(t, run, now, retentionPreset, nil, 100)
	if tight.Load[0] <= soft.Load[0] {
		t.Errorf("an interval of 21 days begins %d review cards today and a chance of recall %d",
			tight.Load[0], soft.Load[0])
	}
	// Both reach the day: what separates them is when the material is begun.
	if tight.Short != 0 || soft.Short != 0 {
		t.Errorf("a month leaves %d review cards short under an interval and %d under a chance",
			tight.Short, soft.Short)
	}
}

// The number of review cards that cannot be learned by the day the preset aims at, at any pace,
// is counted and reported. A review card begun today needs a fortnight to reach a three-week
// interval, so a ten-day horizon leaves every unbegun card of that kind short, while the pace
// covers every card that can be reached.
func TestWhatNoPaceCanReachIsCounted(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 30,
	}
	// One review card with a forty-day interval, and five unbegun cards.
	reviewCard, schedule := makeSentAway("long", now, 30, 40, 60)
	pos := map[review.CardID]review.Schedule{reviewCard: schedule}

	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 10)
	p.Rule, p.Interval = review.RuleInterval, 21

	got := runProjection(t, run, now, p, pos, 5)
	if got.Short != 5 {
		t.Errorf("ten days leave %d of the six review cards short, want the five unbegun",
			got.Short)
	}
	// The pace is the one that gets every review card that can there, which is
	// all of them at once.
	if got.Load[0] < 5 {
		t.Errorf("the day began %d of the five it cannot learn in time", got.Load[0])
	}

	// The same vault under a rule ten days can meet.
	retentionPreset := p
	retentionPreset.Rule = review.RuleRetention
	if short := runProjection(t, run, now, retentionPreset, pos, 5).Short; short != 0 {
		t.Errorf("a review card is learned the day it is answered, and %d stand short", short)
	}

	// And under the same rule with a year to do it in. What can be reached is
	// worked out over the days to the day named and not over the horizon.
	far := p
	far.By = now.AddDate(0, 0, 365)
	if short := runProjection(t, run, now, far, pos, 5).Short; short != 0 {
		t.Errorf("a year leaves %d review cards short of a three-week interval", short)
	}
}

// A preset aiming at no day has nothing it cannot reach.
func TestAPresetAimingAtNoDayIsNeverShort(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 7,
	}
	p := review.NewDefaultPreset()
	p.Rule, p.Interval = review.RuleInterval, 21

	if short := runProjection(t, run, now, p, nil, 20).Short; short != 0 {
		t.Errorf("a preset steered by its minutes left %d review cards short", short)
	}
}

// The day on which the whole material is learned is reported where such a day exists. An
// interval is passed once and stays passed, so the last review card to pass it does so on a
// definite day. A chance of recall is a level that falls as a card fades and rises when answered,
// so no day holds all of them at once. A preset aiming at a date is reported by its date.
func TestProjection_LearnedDayByRule(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 40)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 120}

	preset := review.NewDefaultPreset()
	preset.Goal, preset.ReviewsADay, preset.NewADay = review.GoalRetention, 9999, 50
	preset.Rule, preset.Interval = review.RuleInterval, 21

	if got := runProjection(t, run, now, preset, pos, 0).Learns; got < 0 {
		t.Errorf("an interval of 21 days is reached on day %d", got)
	}

	// The same material counted by a chance of recall.
	level := preset
	level.Rule = review.RuleRetention
	if got := runProjection(t, run, now, level, pos, 0).Learns; got != projection.LearnsUnasked {
		t.Errorf("a material counted by a chance of recall is all learned on day %d", got)
	}

	// And the same material under a date, which is its own answer.
	dated := preset
	dated.Goal, dated.By = review.GoalDate, now.AddDate(0, 0, 60)
	if got := runProjection(t, run, now, dated, pos, 0).Learns; got != projection.LearnsUnasked {
		t.Errorf("a preset aiming at a day answers with day %d beside it", got)
	}
	// A date is qualified by the count that no pace can complete.
	if got := runProjection(t, run, now, dated, pos, 0).Short; got < 0 {
		t.Errorf("a date says %d review cards cannot get there", got)
	}
}

// The day a review card reports from daysToLearn is the day the projection learns it. The pace
// of a date is computed from the first and the projection from the second, so a card begun today
// is learned on the day the pace predicted.
func TestLearningAndTheProjectionAreOneDay(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	delta := review.NewFSRS()
	// A day long enough and a budget large enough that nothing but the rule
	// decides when the one review card is learned.
	p := review.NewDefaultPreset()
	p.Goal, p.MinutesADay = review.GoalMinutes, int(review.GetMinutesADayBounds().Max)
	p.NewADay, p.ReviewsADay, p.IsEvenLoad = 1, 1000, false
	p.Rule = review.RuleInterval

	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 400}
	for _, interval := range []int{1, 2, 5, 7, 14, 21, 30, 60} {
		one := p
		one.Interval = interval
		learns := -1
		for day, dayProj := range runProjection(t, run, now, one, nil, 1).Through {
			if dayProj >= 1 {
				learns = day
				break
			}
		}
		if got := getDaysToLearn(delta, getAheadDay(), one, now); got != learns {
			t.Errorf("an interval of %d days daysToLearn in %d days of review, and the "+
				"projection learns the review card on day %d", interval, got, learns)
		}
	}
}

// A date learns the same material whether or not the days are evened out. The pace of a date
// simulates a review card with no day chosen for it, and the run chooses one. The days beyond
// the front of a run carry nothing, so the lightest day of a window is its last, and every
// review card would be presented later than the pace predicted.
func TestADateReachesTheSameMaterialWithTheDaysEvenedOut(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 21)
	p.Rule, p.Interval = review.RuleInterval, 21
	p.MinutesADay, p.NewADay, p.ReviewsADay = 20, 8, 45

	run := reviewRun{
		By: review.NewFSRSAt(p.Retention), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 22,
	}
	even, flat := p, p
	even.IsEvenLoad, flat.IsEvenLoad = true, false
	got, was := runProjection(t, run, now, even, nil, 40), runProjection(t, run, now, flat, nil, 40)

	if got.Through[21] != was.Through[21] {
		t.Errorf("the day it aims at gets through %v of the material with the days evened "+
			"out and %v without", got.Through[21], was.Through[21])
	}
	// The pace achieves the target: the count reported as unreachable at any pace
	// equals the count the run leaves unlearned.
	if got.Short != 0 || got.Through[21] < 0.5 {
		t.Errorf("the pace leaves %d review cards short and gets through %v of the material",
			got.Short, got.Through[21])
	}
}

// The pace of a date counts the days the preset admits, and no others. A day of the week at
// none of the load schedules nothing, and dividing the material by the calendar puts on the
// surviving days a load they were never paced for, leaving cards unlearned with nothing saying so.
func TestADateIsPacedOverTheDaysThePresetAdmits(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 21)
	p.Rule, p.Interval = review.RuleInterval, 21
	p.MinutesADay, p.NewADay, p.ReviewsADay = 20, 8, 45
	p.Load = map[time.Weekday]int{time.Saturday: 0, time.Sunday: 0}

	run := reviewRun{
		By: review.NewFSRSAt(p.Retention), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 22,
	}
	got := runProjection(t, run, now, p, nil, 40)
	if got.Through[21] < 1 || got.Short != 0 {
		t.Errorf("a week of five days gets through %v of the material by the day it aims "+
			"at, and %d review cards stand short", got.Through[21], got.Short)
	}
	// And the week the preset admits is fewer days, so each of them begins more.
	whole := p
	whole.Load = nil
	if flat := runProjection(t, run, now, whole, nil, 40); flat.Load[0] >= got.Load[0] {
		t.Errorf("a week of five days begins %d review cards today and a week of seven %d",
			got.Load[0], flat.Load[0])
	}
}

// Every figure a projection reports is a finite number in its valid range.
//
// The scheduler divides by stability, so a review card reduced by a long
// run of lapses to zero stability yields an infinite value, and the retained
// share of the material is the mean over every review card.
func TestNoFigureOfAProjectionIsUnreadable(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	// One review card with zero stability, among forty unbegun cards.
	overdue := review.Schedule{
		Last: now.AddDate(0, 0, -1), Due: now.AddDate(0, 0, -1),
		Difficulty: 9, Reps: 300, Lapses: 300, Phase: 2,
	}
	pos := map[review.CardID]review.Schedule{{Card: "overdue", Template: "Say it"}: overdue}

	p := review.NewDefaultPreset()
	p.Goal, p.MinutesADay = review.GoalMinutes, 1440
	p.NewADay, p.ReviewsADay = 40, 4000
	run := reviewRun{
		By: review.NewFSRS(), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 30,
		Retains: everyDay(30),
	}
	got := runProjection(t, run, now, p, pos, 40)

	for day := range len(got.Through) {
		one, answers := got.Retained.GetShare(day)
		if !answers {
			t.Fatalf("day %d answers no retention", day)
		}
		if math.IsNaN(one) || one < 0 || one > 1 {
			t.Fatalf("day %d leaves %v of the material in the head", day, one)
		}
	}
	for day, one := range got.Through {
		if math.IsNaN(one) || one < 0 || one > 1 {
			t.Fatalf("day %d gets through %v of the material", day, one)
		}
	}
	if math.IsNaN(got.ReviewsADay) || math.IsNaN(got.MinutesADay) {
		t.Errorf("the run answers %v cards a day in %v minutes",
			got.ReviewsADay, got.MinutesADay)
	}
}

// The pace of a date carries the share of the load its day of the week carries. The pace is a
// whole day's share of the material, and its day keeps as much of it as of everything else. A
// Saturday at half was handed a whole day of new material, and the days around it were paced as
// though it had carried its own.
func TestThePaceOfADateCarriesTheDaysShareOfTheLoad(t *testing.T) {
	// A Saturday, so the light day is the requested day.
	now := getDayStart(time.Date(2026, 3, 7, 9, 41, 0, 0, time.Local))
	if now.Weekday() != time.Saturday {
		t.Fatalf("the day the pace is asked on is a %v", now.Weekday())
	}
	p := review.NewDefaultPreset()
	p.Goal, p.By = review.GoalDate, now.AddDate(0, 0, 9)
	p.Rule, p.Retention = review.RuleRetention, 0.9

	whole := p.GetAllowance(getAheadDay(), now, review.Spent{}, 40, 0)
	p.Load = map[time.Weekday]int{time.Saturday: 50}
	half := p.GetAllowance(getAheadDay(), now, review.Spent{}, 40, 0)

	if half.Keeps.New >= whole.Keeps.New {
		t.Errorf("a Saturday at half the load is paced %d review cards and a whole Saturday %d",
			half.Keeps.New, whole.Keeps.New)
	}
}

// The recall assumption of a projection is an input to the run.
//
// A run with full recall leaves a review card where the scheduler leaves one
// answered well, and a run with the modeled recall leaves it at the expected
// value, which is between the two.
func TestWhatAProjectionAssumesAboutRecallIsAnInputToTheRun(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 40)

	// One day of review, so every review card falling due in it is answered once
	// and left where that answer leaves it.
	p := review.Preset{
		Goal: review.GoalRetention, ReviewsADay: 9999, NewADay: 0, MinutesADay: 0,
	}
	run := reviewRun{
		By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 1, Retains: []int{0},
	}

	fullRecallRun := run
	fullRecallRun.Recalls = getFullRecall
	modeled := runProjection(t, run, now, p, pos, 0)
	nothing := runProjection(t, fullRecallRun, now, p, pos, 0)

	// The two runs answer the same cards, and leave them in different places.
	if modeled.Answered != nothing.Answered || modeled.Answered == 0 {
		t.Fatalf("the two runs answered %d and %d", modeled.Answered, nothing.Answered)
	}
	forgot, _ := nothing.Retained.GetShare(0)
	middle, _ := modeled.Retained.GetShare(0)
	if forgot <= middle {
		t.Errorf("assuming nothing is forgotten leaves %v of the material in the head, "+
			"and following the middle of what a card may do leaves %v", forgot, middle)
	}

	// A run given the modeled recall explicitly equals a run with the default recall.
	response := run
	response.Recalls = review.GetModeledRecall
	if got, _ := runProjection(t, response, now, p, pos, 0).Retained.GetShare(0); got != middle {
		t.Errorf("told what the model says the run retained %v, and told nothing %v",
			got, middle)
	}
}

func makeOverdueCards(
	delta review.Scheduler, pos time.Time, reviewCards int,
) map[review.CardID]review.Schedule {
	out := make(map[review.CardID]review.Schedule, reviewCards)
	for i := range reviewCards {
		out[review.CardID{Card: fmt.Sprintf("due%06d", i), Template: "Recognize"}] =
			delta.Next(review.Schedule{}, pos.AddDate(0, 0, -60), review.Good)
	}
	return out
}
