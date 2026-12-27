package flashcards_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// The range a date is chosen from depends on the vault and not on the date, so
// a date close to today still yields a range that can be dragged out.
func TestProjectCurve_NearDateKeepsExtensionRange(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(30))
	// The day after tomorrow is the shortest selectable range.
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 2).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	// Thirty unreviewed review cards result in at least a 30-day range.
	if last := got.Grid[len(got.Grid)-1]; last < 30 {
		t.Errorf("a date two days off is a range of %v days, and the material is 30 cards", last)
	}
	if got.Now.Index < 0 {
		t.Errorf("got.Now.Index = %d, want >= 0 (point: %+v)", got.Now.Index, got.Now)
	}
	if got.Points[got.Now.Index].Minutes <= got.Points[len(got.Points)-1].Minutes {
		t.Errorf("the day named costs %v minutes a day and the furthest day %v",
			got.Points[got.Now.Index].Minutes, got.Points[len(got.Points)-1].Minutes)
	}
}

// The backlog measure of a curve uses the same horizon on every goal.
//
// A goal of a date runs each place to its own day, and a place at the short end of
// the range is still evaluated for how long a backlog takes to clear over the
// horizon that every other place uses.
func TestABacklogIsMeasuredOverTheSameHorizonOnEveryGoal(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 3).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Grid[0] != 1 {
		t.Fatalf("the curve begins %v days off", got.Grid[0])
	}
	for i, one := range got.Points {
		if len(one.Backlog) < flashcards.Ahead {
			t.Errorf("%v days off carries %d days of backlog, and a clearing is asked "+
				"over %d", got.Grid[i], len(one.Backlog), flashcards.Ahead)
		}
	}
}

// A day at none of the load is no session, so the curve draws the day after it.
//
// A weekday with no load has no session. The case arises when the load of the
// current weekday is set to zero, and a curve reading zero at every
// place of the range would not inform the setting it is meant to steer.
func TestACurveOnADayAtNoneOfTheLoadDrawsTheNextSession(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(30))
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}
	if getNoon().Weekday() != time.Monday {
		t.Fatalf("the day these curves are drawn on is a %v", getNoon().Weekday())
	}
	p.Load = map[time.Weekday]int{time.Monday: 0}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Points[0].Reviews == 0 {
		t.Error("the shortest day of the range draws nothing")
	}
	if first, last := got.Points[0].Reviews, got.Points[len(got.Points)-1].Reviews; !(last > first) {
		t.Errorf("the range runs from %g cards to %g, and says nothing about the setting",
			first, last)
	}
}

// A day at none of the load that is not today leaves the curve where it was.
// What it changes is what those days do further out, on the band beside it.
func TestADayAtNoneOfTheLoadAwayFromTodayPreservesTheCurve(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}
	if getNoon().Weekday() == time.Saturday {
		t.Fatal("the day these curves are drawn on is the day being given nothing")
	}

	was, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	light := p
	light.Load = map[time.Weekday]int{time.Saturday: 0}
	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", light)
	if err != nil {
		t.Fatal(err)
	}

	for i := range got.Points {
		if got.Points[i].Reviews != was.Points[i].Reviews || got.Points[i].Minutes != was.Points[i].Minutes {
			t.Errorf("at %g the curve draws %g cards in %g minutes, and drew %g in %g",
				got.Grid[i], got.Points[i].Reviews, got.Points[i].Minutes,
				was.Points[i].Reviews, was.Points[i].Minutes)
		}
	}
}

// The count of review cards that cannot be learned in time is reported on the curve.
func TestACurveOfADateReturnsWhatNoPaceReaches(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(30))
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 3).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleInterval, Interval: 21,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cards == 0 {
		t.Fatal("the preset schedules nothing, and there is nothing to fall short")
	}
	if first := got.Points[0]; first.Short != got.Cards {
		t.Errorf("%s leaves %d of the %d review cards short, and a day is no time to learn any",
			got.Days[0], first.Short, got.Cards)
	}
	if last := got.Points[len(got.Points)-1]; last.Short != 0 {
		t.Errorf("%s leaves %d review cards short, and it is %v days off",
			got.Days[len(got.Days)-1], last.Short, got.Grid[len(got.Grid)-1])
	}
	for i := 1; i < len(got.Points); i++ {
		if got.Points[i].Short > got.Points[i-1].Short {
			t.Errorf("%s leaves %d short and %s, a day earlier, leaves %d",
				got.Days[i], got.Points[i].Short, got.Days[i-1], got.Points[i-1].Short)
		}
	}
	// A day nothing can be learned by is met by the pace all the same: every
	// review card that can be learned by it is, and there are none.
	if !got.Points[0].IsEnough {
		t.Error("a day no review card can be learned by is not met by the pace that reaches every one that can")
	}
}

func getLearnedDays(t *testing.T, s vaulted, p review.Preset) []int {
	t.Helper()
	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	var out []int
	for _, one := range got.Points {
		if len(out) == 0 || out[len(out)-1] != one.Learned {
			out = append(out, one.Learned)
		}
	}
	return out
}

// The learned count for today depends on the rule and its threshold and on nothing else.
// It is read off the schedules the vault already holds, before a projected day is spent, so no
// budget, share of the day or share of the week can reach it.
func TestWhatExistsLearnedTodayMovesWithTheRuleAlone(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	// Every card is answered on days in the past and none is due for months: the
	// intervals are long and the recall probability today is low.
	for back := 240; back >= 180; back -= 15 {
		record := s.run(t, getNoon().AddDate(0, 0, -back))
		for i := range 30 {
			answer(t, record, cardID(i), 6*time.Second)
		}
	}

	base := review.NewDefaultPreset()
	base.Goal, base.MinutesADay = review.GoalMinutes, 20
	base.NewADay, base.ReviewsADay = 8, 45
	base.Rule, base.Interval = review.RuleInterval, 21

	learned := getLearnedDays(t, s, base)
	if len(learned) != 1 || learned[0] == 0 {
		t.Fatalf("got learned = %v, want non-empty and non-zero", learned)
	}

	for _, one := range []struct {
		what  string
		alter func(p *review.Preset)
	}{
		{"a budget spent on every showing", func(p *review.Preset) {
			p.Counts = review.BudgetUnitShows
		}},
		{"a day spent on new cards first", func(p *review.Preset) { p.Backlog = 0 }},
		{"an even load off", func(p *review.Preset) { p.IsEvenLoad = false }},
		{"a Saturday at nothing", func(p *review.Preset) {
			p.Load = map[time.Weekday]int{time.Saturday: 0}
		}},
		{"no new cards a day", func(p *review.Preset) { p.NewADay = 0 }},
		{"one review a day", func(p *review.Preset) { p.ReviewsADay = 1 }},
		{"a minute a day", func(p *review.Preset) { p.MinutesADay = 1 }},
		{"a goal of retention", func(p *review.Preset) { p.Goal = review.GoalRetention }},
	} {
		p := base
		one.alter(&p)
		if got := getLearnedDays(t, s, p); !reflect.DeepEqual(got, learned) {
			t.Errorf("%s moved what stands learned from %v to %v", one.what, learned, got)
		}
	}

	// And what does move it: the rule, and the threshold that rule reads.
	other := base
	other.Rule = review.RuleRetention
	if got := getLearnedDays(t, s, other); reflect.DeepEqual(got, learned) {
		t.Errorf("a material months past its answers stands %v learned under both rules", got)
	}
	tighter := base
	tighter.Interval = int(review.GetIntervalBounds().Max)
	if got := getLearnedDays(t, s, tighter); got[0] >= learned[0] {
		t.Errorf("an interval of a year learns %v of what an interval of three weeks learns %v",
			got, learned)
	}
}

// The day on which the whole material is learned is drawn for a minutes goal and
// a retention goal, and not for a date goal, where the preset's own date applies.
//
// It is a prediction under the assumption that every scheduled card is recalled,
// so it is computed from a run of its own and not from the run of the curve.
func TestCurves_MinutesAndRetentionGoalsNameLearnedDay(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	for back := 60; back >= 15; back -= 15 {
		record := s.run(t, getNoon().AddDate(0, 0, -back))
		for i := range 20 {
			answer(t, record, cardID(i), 6*time.Second)
		}
	}

	p := review.NewDefaultPreset()
	p.MinutesADay, p.NewADay, p.ReviewsADay = 20, 4, 60
	p.Rule, p.Interval = review.RuleInterval, 21

	for _, goal := range []review.Goal{review.GoalMinutes, review.GoalRetention} {
		one := p
		one.Goal = goal
		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", one)
		if err != nil {
			t.Fatal(err)
		}
		named := false
		for i, place := range got.Points {
			if place.Learns == review.LearnsUnasked {
				t.Errorf("steered by its %s, %v names no day the material is learned",
					goal, got.Grid[i])
			}
			if place.Learns >= 0 {
				named = true
			}
		}
		if !named {
			t.Errorf("steered by its %s, no place of the curve reaches that day", goal)
		}
	}

	dated := p
	dated.Goal = review.GoalDate
	dated.By = getNoon().AddDate(0, 0, 40).Truncate(24 * time.Hour)
	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", dated)
	if err != nil {
		t.Fatal(err)
	}
	for i, place := range got.Points {
		if place.Learns != review.LearnsUnasked {
			t.Errorf("aiming at a day, %v names day %d as well", got.Grid[i], place.Learns)
		}
	}
}

func TestOverdueCardsClearSoonerOnALongerDay(t *testing.T) {
	t.Parallel()
	s := newBacklogVault(t, "goal: minutes_a_day\nminutes_a_day: 4\nnew_a_day: 2\nreviews_a_day: 40\n")
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 4, NewADay: 2, ReviewsADay: 40, Retention: 0.9}

	byMinutes, err := s.curves(getSaturday()).Execute(t.Context(), s.vault, "On.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if byMinutes.Overdue != 20 || byMinutes.Unbegun != 20 {
		t.Errorf("%d cards are overdue and %d are new, want 20 of each", byMinutes.Overdue, byMinutes.Unbegun)
	}
	short, long := byMinutes.Points[0].Clears, byMinutes.Points[len(byMinutes.Points)-1].Clears
	if long <= 0 {
		t.Fatalf("the longest day clears the overdue cards in %d days", long)
	}
	if short != -1 && short <= long {
		t.Errorf("the shortest day clears the overdue cards in %d days and the longest in %d", short, long)
	}

	p.Goal = review.GoalRetention
	byRetention, err := s.curves(getSaturday()).Execute(t.Context(), s.vault, "On.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if byRetention.Overdue != byMinutes.Overdue {
		t.Errorf("%d cards are overdue under a goal of retention, want %d", byRetention.Overdue, byMinutes.Overdue)
	}
}

func TestAVaultWithoutAnswersHasNothingOverdue(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"On.md":       preset("goal: minutes_a_day\nminutes_a_day: 4\n"),
		"decks/On.md": deckOf("On", 40, 0),
	})
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 4, NewADay: 2, ReviewsADay: 40}

	got, err := s.curves(getSaturday()).Execute(t.Context(), s.vault, "On.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Overdue != 0 {
		t.Errorf("%d cards are overdue, want none", got.Overdue)
	}
	for i, one := range got.Points {
		if one.Clears != 0 {
			t.Errorf("a day of %v minutes clears the overdue cards in %d days, want 0", got.Grid[i], one.Clears)
		}
	}
}
