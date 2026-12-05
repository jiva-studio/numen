package flashcards_test

import (
	"math"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
)

// The minutes a day a projection reports are the minutes its answers cost. The
// projection counts them day by day over the whole vault; this counts them one
// review card at a time, walking from one review of that card to the next, and
// the two meet.
func TestMinutesADayCountedOneCardAtATime(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	cost := review.AnswerCost{New: 20 * time.Second, Review: 9 * time.Second}
	days := 60

	pos := makeLearnedCards(delta, now, 40)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: cost, Days: days}
	// Nothing is capped and no card is new, so every review card falls due on its
	// own and the two counts are of the same answers.
	p := review.Preset{
		Goal: review.GoalRetention, ReviewsADay: 100000, NewADay: 0, MinutesADay: 0,
	}
	got := runProjection(t, run, now, p, pos, 0)

	answers := 0
	for _, c := range pos {
		answers += countRounds(delta, c, now, days)
	}
	want := (time.Duration(answers) * cost.Review).Minutes() / float64(days)

	if got.Answered != answers {
		t.Errorf("the projection gave %d answers, counted one card at a time they are %d",
			got.Answered, answers)
	}
	if math.Abs(got.MinutesADay-want) > 1e-9 {
		t.Errorf("minutes a day = %v, counted one card at a time %v", got.MinutesADay, want)
	}
}

func countRounds(
	delta review.Scheduler, c review.Schedule, from time.Time, days int,
) int {
	last := from
	for range days {
		last = getAheadDay().GetEnd(last)
	}

	out, pos := 0, from
	for {
		when := pos
		if c.Due.After(pos) {
			when = getDayStart(c.Due)
		}
		if !when.Before(last) {
			return out
		}
		out++

		back := review.Recall(when.Sub(c.Last), c.Stability)
		good, again := delta.Next(c, when, review.Good), delta.Next(c, when, review.Again)
		away := back*good.Due.Sub(when).Seconds() + (1-back)*again.Due.Sub(when).Seconds()
		c = good
		c.Stability = good.Stability*back + again.Stability*(1-back)
		c.Difficulty = good.Difficulty*back + again.Difficulty*(1-back)
		c.Due = when.Add(time.Duration(away * float64(time.Second)))

		// One answer a day: a card rescheduled minutes ahead is presented again the next day.
		pos = getAheadDay().GetEnd(when)
	}
}

// A longer day answers more cards and leaves less of the debt standing.
func TestALongerDayAnswersMore(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 60)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 45}

	var reply, due []int
	for minutes := 2; minutes <= 40; minutes += 2 {
		got := runProjection(t, run, now, review.Preset{
			MinutesADay: minutes, ReviewsADay: 9999, NewADay: 5,
		}, pos, 40)
		reply = append(reply, got.Answered)
		due = append(due, got.Due)
	}

	for i := 1; i < len(reply); i++ {
		if reply[i] < reply[i-1] {
			t.Errorf("a longer day gave %d answers, a shorter one %d", reply[i], reply[i-1])
		}
		if due[i] > due[i-1] {
			t.Errorf("a longer day left %d due, a shorter one %d", due[i], due[i-1])
		}
	}
}

// A higher target is shorter intervals, so it is more reviews a day.
func TestAHigherTargetIsMoreReviews(t *testing.T) {
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(review.NewFSRS(), now, 40)

	var minutes []float64
	for share := review.GetRetentionBounds().Min; share <= review.GetRetentionBounds().Max; share += 0.01 {
		run := reviewRun{
			By: review.NewFSRSAt(share), Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 120,
		}
		got := runProjection(t, run, now, review.Preset{ReviewsADay: 9999, Retention: share}, pos, 0)
		minutes = append(minutes, got.MinutesADay)
	}

	for i := 1; i < len(minutes); i++ {
		if minutes[i] < minutes[i-1]-1e-9 {
			t.Errorf("a target of one step higher costs %v minutes a day, the step below it %v",
				minutes[i], minutes[i-1])
		}
	}
}

// A day carrying a share of the load answers that share of the cards.
//
// With a pile deep enough to fill every day, the count is bounded by the
// budget and not by the material: each day answers its full budget, and the
// half-load day answers half of it.
func TestADayCarriesTheShareOfTheLoadItIsGiven(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeOverdueCards(delta, now, 600)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 7}
	p := review.Preset{
		Goal: review.GoalRetention, ReviewsADay: 40,
		Load: map[time.Weekday]int{time.Wednesday: 50, time.Sunday: 20},
	}

	got := runProjection(t, run, now, p, pos, 0)
	for i, day := range weekdays(now, len(got.Load)) {
		want := 40
		switch day {
		case time.Wednesday:
			want = 20
		case time.Sunday:
			want = 8
		}
		if got.Load[i] != want {
			t.Errorf("the %s answered %d review cards, want %d", day, got.Load[i], want)
		}
	}
}

// A day carrying none of the load answers no card, and the following day
// answers the cards that remained.
func TestADayCarryingNoneOfTheLoadConsumesNoCard(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 600)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 14}
	p := review.Preset{
		Goal: review.GoalRetention, NewADay: 20, ReviewsADay: 40, IsEvenLoad: true,
		Load: map[time.Weekday]int{time.Wednesday: 0},
	}

	got := runProjection(t, run, now, p, pos, 0)
	for i, day := range weekdays(now, len(got.Load)) {
		if day == time.Wednesday && got.Load[i] != 0 {
			t.Errorf("a %s carrying none of the load answered %d", day, got.Load[i])
		}
	}
}

func weekdays(now time.Time, days int) []time.Weekday {
	out := make([]time.Weekday, days)
	open := getDayStart(now)
	for i := range out {
		out[i] = open.Weekday()
		open = getAheadDay().GetEnd(open)
	}
	return out
}

// A preset that schedules nothing projects nothing: no answers, and every
// review card stays overdue.
func TestAPresetSchedulingNothingProjectsNothing(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(getTestEpoch())
	pos := makeLearnedCards(delta, now.AddDate(0, 0, -30), 12)

	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost()}
	nothing := review.Preset{Goal: review.GoalRetention, MinutesADay: 60}
	got := runProjection(t, run, now, nothing, pos, 8)

	if got.Answered != 0 || got.MinutesADay != 0 {
		t.Errorf("projection = %+v, want nothing answered", got)
	}
	if got.Seen != len(pos) || got.ReviewCards != len(pos)+8 {
		t.Errorf("got Seen=%d Review cards=%d, want Seen=%d Review cards=%d", got.Seen, got.ReviewCards, len(pos), len(pos)+8)
	}
}

// A backlog is cleared the sooner the longer the day, and a pace that never
// gets through it answers NeverClears.
func TestHowLongABacklogConsumesToClear(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	// Two hundred review cards last answered sixty days ago, which is a vault a
	// person has been away from.
	pos := makeLearnedCards(delta, now, 200)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost()}

	if got := countOverdue(getAheadDay(), pos, now); got == 0 {
		t.Fatal("got 0 overdue cards, want > 0")
	}

	// A day of one review is a day that never gets through two hundred of them.
	starved := runProjection(t, run, now, review.Preset{
		Goal: review.GoalRetention, NewADay: 0, ReviewsADay: 1,
	}, pos, 0)
	if starved.Clears != projection.NeverClears {
		t.Errorf("one review a day clears the backlog in %d days", starved.Clears)
	}

	// A day that carries the whole load clears it at once.
	freely := runProjection(t, run, now, review.Preset{
		Goal: review.GoalRetention, NewADay: 0, ReviewsADay: 9999,
	}, pos, 0)
	if freely.Clears != 1 {
		t.Errorf("a day carrying the whole load clears the backlog in %d days", freely.Clears)
	}

	// And a day between the two takes longer than the one above it.
	slower := runProjection(t, run, now, review.Preset{
		Goal: review.GoalRetention, NewADay: 0, ReviewsADay: 20,
	}, pos, 0)
	if slower.Clears <= freely.Clears || slower.Clears == projection.NeverClears {
		t.Errorf("twenty reviews a day clears in %d days and the whole load in %d",
			slower.Clears, freely.Clears)
	}
}

// A vault with nothing overdue has nothing to clear, whatever the day runs to.
func TestNothingOverdueClearsInNoDays(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost()}

	// Vault with only unreviewed cards: none have scheduled reviews.
	pos := map[review.CardID]review.Schedule{}
	if got := countOverdue(getAheadDay(), pos, now); got != 0 {
		t.Errorf("got %d overdue cards, want 0", got)
	}
	got := runProjection(t, run, now, review.Preset{
		Goal: review.GoalRetention, NewADay: 1, ReviewsADay: 1,
	}, pos, 40)
	if got.Clears != 0 {
		t.Errorf("a vault with nothing overdue clears in %d days", got.Clears)
	}
}

// A day that begins new cards still clears the backlog it answered.
//
// A card begun in the morning is presented again ten minutes later, so it is due
// before the end of the day. It is not part of the backlog remaining after
// the day.
func TestBeginningNewCardsDoesNotHoldTheBacklogOpen(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	// Sixty review cards overdue, and material enough to be starting new ones on
	// every day of the projection.
	pos := makeLearnedCards(delta, now, 60)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost()}
	p := review.Preset{
		Goal: review.GoalRetention, NewADay: 5, ReviewsADay: 9999,
	}

	if got := countOverdue(getAheadDay(), pos, now); got == 0 {
		t.Fatal("got 0 overdue cards, want > 0")
	}
	got := runProjection(t, run, now, p, pos, 500)
	if got.Clears != 1 {
		t.Errorf("a day carrying the whole backlog clears it in %d days", got.Clears)
	}
	if got.Seen == len(pos) {
		t.Fatal("no new card was begun, and the day that begins them is not under test")
	}
}

// The daily backlog series is the source of the band under the curve: it
// starts at the current pile size, and the first day with an empty pile is
// the clearing day.
func TestTheBacklogDayByDayAgreesWithTheDayItClears(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now, 200)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost()}

	for _, one := range []struct {
		what string
		p    review.Preset
	}{
		{"a starved day", review.Preset{Goal: review.GoalRetention, ReviewsADay: 3}},
		{"a day of twenty", review.Preset{Goal: review.GoalRetention, ReviewsADay: 20}},
		{"a day of all of it", review.Preset{Goal: review.GoalRetention, ReviewsADay: 9999}},
	} {
		got := runProjection(t, run, now, one.p, pos, 0)
		if len(got.Backlog) != got.Days {
			t.Errorf("%s projected %d days and left a backlog of %d",
				one.what, got.Days, len(got.Backlog))
		}
		for day, backlog := range got.Backlog {
			if backlog < 0 {
				t.Errorf("%s: got backlog = %d on day %d, want >= 0", one.what, backlog, day)
			}
		}

		first := projection.NeverClears
		for day, backlog := range got.Backlog {
			if backlog == 0 {
				first = day + 1
				break
			}
		}
		if got.Clears != first {
			t.Errorf("%s clears on day %d and the backlog reaches nothing on day %d",
				one.what, got.Clears, first)
		}
	}
}

// A day the preset does not admit answers nothing, so the overdue pile
// cannot shrink on it: across such a day the pile stays the same or grows.
func TestAPausedDayNeverDropsTheOverduePile(t *testing.T) {
	delta := review.NewFSRS()
	now := getDayStart(time.Date(2026, 3, 2, 9, 41, 0, 0, time.Local))
	pos := makeLearnedCards(delta, now.AddDate(0, 0, -40), 300)
	run := reviewRun{By: delta, Day: getAheadDay(), Cost: review.GetDefaultCost(), Days: 28}

	for what, load := range map[string]map[time.Weekday]int{
		"a week of nothing": {
			time.Monday: 0, time.Tuesday: 0, time.Wednesday: 0, time.Thursday: 0,
			time.Friday: 0, time.Saturday: 0, time.Sunday: 0,
		},
		"a Wednesday and a Sunday of nothing": {time.Wednesday: 0, time.Sunday: 0},
	} {
		p := review.Preset{
			Goal: review.GoalRetention, NewADay: 20, ReviewsADay: 40,
			IsEvenLoad: true, Load: load,
		}
		got := runProjection(t, run, now, p, pos, 60)
		if len(got.Admitted) != len(got.Backlog) {
			t.Fatalf("%s: %d days admitted against %d of backlog",
				what, len(got.Admitted), len(got.Backlog))
		}
		for day := 1; day < len(got.Backlog); day++ {
			if got.Admitted[day] {
				continue
			}
			if got.Backlog[day] < got.Backlog[day-1] {
				t.Errorf("%s: day %d admits nothing and the pile fell from %d to %d",
					what, day, got.Backlog[day-1], got.Backlog[day])
			}
			if got.Load[day] != 0 {
				t.Errorf("%s: day %d admits nothing and answered %d",
					what, day, got.Load[day])
			}
		}
	}
}

func makeSentAway(
	name string, pos time.Time, since, away int, stability float64,
) (review.CardID, review.Schedule) {
	last := pos.AddDate(0, 0, -since)
	return review.CardID{Card: name, Template: "Recognize"}, review.Schedule{
		Due: last.AddDate(0, 0, away), Last: last, Reps: 3,
		Stability: stability, Difficulty: 5, Phase: 2,
	}
}
