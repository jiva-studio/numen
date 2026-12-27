package flashcards_test

import (
	"errors"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// The day the file names is a place of the grid, and the mark relies on it.
//
// The mark is placed on the range and the figures under it are read at the mark,
// so they are the figures of the day the file names and not of an adjacent day.
func TestTheMarkOfADateExistsOnTheDayTheFileNames(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	for _, days := range []int{1, 2, 7, 14, 21, 30, 90, 365} {
		p := review.Preset{
			Goal: review.GoalDate, By: getNoon().AddDate(0, 0, days).Truncate(24 * time.Hour),
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
			Rule: review.RuleRetention, Retention: 0.9,
		}

		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
		if err != nil {
			t.Fatal(err)
		}
		if got.Now.Index < 0 {
			t.Fatalf("a date %d days off stands nowhere on its own range", days)
		}
		if got.Days[got.Now.Index] != got.Now.Day {
			t.Errorf("a date %d days off is marked at %s and the place under the mark is %s",
				days, got.Now.Day, got.Days[got.Now.Index])
		}
		if got.Grid[got.Now.Index] != got.Now.Value {
			t.Errorf("a date %d days off is marked at %v days and the place under the mark "+
				"is %v days", days, got.Now.Value, got.Grid[got.Now.Index])
		}
		// The range still begins tomorrow and still runs past the day named.
		if got.Grid[0] != 1 {
			t.Errorf("a date %d days off draws a range beginning %v days off", days, got.Grid[0])
		}
		for i := 1; i < len(got.Grid); i++ {
			if got.Grid[i] <= got.Grid[i-1] {
				t.Fatalf("a date %d days off runs %v then %v",
					days, got.Grid[i-1], got.Grid[i])
			}
		}
	}
}

// Each place of a date's range is read on the day it names.
//
// Past that day the preset schedules nothing, so a debt read at the end of the
// horizon is overdue against no schedule, and a retained share read there covers
// material no schedule reviews.
func TestAPlaceOfADateIsReadOnTheDayItNames(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 30).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleRetention, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Now.Index < 0 {
		t.Fatal("got.Now.Index < 0, want valid index on curve")
	}
	currentPoint := got.Points[got.Now.Index]
	if currentPoint.Share < 1 {
		t.Fatalf("got currentPoint.Share = %v, want >= 1", currentPoint.Share)
	}
	if currentPoint.Due != 0 {
		t.Errorf("got currentPoint.Due = %d, want 0", currentPoint.Due)
	}
	if currentPoint.Retained < 0.5 {
		t.Errorf("got currentPoint.Retained = %v, want >= 0.5", currentPoint.Retained)
	}
}

// A place of a date's range is one run, and everything read off it agrees.
// The preset's own date schedules nothing past the day it names, so a separate run for the height
// would draw material forgotten at every later place while the mark reports the day as met.
func TestAPlaceOfADateIsOneRun(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 5).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleRetention, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	for i, one := range got.Points {
		if i > 0 && got.Points[i-1].IsEnough && !one.IsEnough {
			t.Errorf("%s is got through and %s, a day later, is not",
				got.Days[i-1], got.Days[i])
		}
	}
}

// A day at none of the load is no session under a date either, so the curve
// draws the day after it.
func TestACurveOfADateOnADayAtNoneOfTheLoadDrawsTheNextSession(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	if getNoon().Weekday() != time.Monday {
		t.Fatalf("the day these curves are drawn on is a %v", getNoon().Weekday())
	}
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 20).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleRetention, Retention: 0.9,
		Load: map[time.Weekday]int{time.Monday: 0},
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	for i, one := range got.Points {
		if one.Reviews == 0 {
			t.Fatalf("%s draws nothing for the day of review it names", got.Days[i])
		}
	}
}

// The day suggested for a date is a day the material can be learned by.
//
// It is the soonest day whose cost fits the minutes the preset keeps and that
// leaves no card out of reach; a range whose first day leaves the whole material
// out of reach does not suggest tomorrow.
func TestTheDaySuggestedForADateGetsThroughTheMaterial(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 25).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleInterval, Interval: 21, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Suggested == projection.GetOutsideGrid() {
		t.Fatal("got.Suggested is outside the grid, want valid suggested point")
	}
	suggestedPoint := got.Points[got.Suggested.Index]
	if suggestedPoint.Short != 0 || !suggestedPoint.IsEnough || suggestedPoint.Share < 1 {
		t.Errorf("%s: got Short = %d, IsEnough = %v, Share = %v; want Short = 0, IsEnough = true, Share >= 1",
			got.Suggested.Day, suggestedPoint.Short, suggestedPoint.IsEnough, suggestedPoint.Share)
	}
	// And it is the soonest such day.
	for i, one := range got.Points {
		if i < got.Suggested.Index && one.Short == 0 && one.IsEnough &&
			one.Minutes <= float64(p.MinutesADay) {
			t.Errorf("%s is suggested and %s, earlier, is through the material too",
				got.Suggested.Day, got.Days[i])
		}
	}
}

// A preset aiming at a day and naming none schedules nothing.
//
// The budget its goal names is the day, and a goal that cannot read its own
// budget is the pause a budget of zero is. Every overdue review card was handed
// over instead, with no count and no minutes to close the day.
func TestADateNamingNoDaySchedulesNothing(t *testing.T) {
	t.Parallel()
	p := review.Preset{
		Goal: review.GoalDate, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}
	if !p.IsPaused(getToday(), getNoon()) {
		t.Error("a preset aiming at a day and naming none schedules something")
	}
	admits := p.GetAllowance(getToday(), getNoon(), review.Spent{}, 30, 0)
	if !admits.IsPaused() {
		t.Errorf("the day of a preset aiming at no day admits %+v", admits)
	}
}

// A day further off than the projection extends has no place on the range, and
// the range is drawn as far as it extends.
//
// A date ten years away shows where the day falls outside the range, so the curve
// is non-empty. A date already past yields an empty curve; the two cases differ.
func TestADateFurtherOffThanTheProjectionReachesStillDrawsARange(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 2)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(20, 0, 0).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		Rule: review.RuleRetention, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grid) == 0 {
		t.Fatal("a day twenty years off draws no range at all, as a day already past does")
	}
	if got.Now != projection.GetOutsideGrid() {
		t.Errorf("got.Now = %+v, want %+v", got.Now, projection.GetOutsideGrid())
	}
}

// The curve starts from the current day, which may be partly complete.
//
// The first place of a run is the remainder of the current day and not a full day:
// it draws what a session opened now would contain. Re-opening the tab in the
// evening does not draw an already spent day as a day still to come.
func TestACurveDrawsWhatIsLeftOfTheDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(30))
	// The session and curve are evaluated for one day.
	write(t, s, "Sanskrit.md", vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\n"+
		"minutes_a_day: 3\nnew_a_day: 0\nreviews_a_day: 0\n---\n\n# Sanskrit\n"))
	// Every review card is due today, at six seconds per answer.
	before := s.run(t, getNoon().AddDate(0, 0, -30))
	for i := range 30 {
		answer(t, before, cardID(i), 6*time.Second)
	}
	p := review.Preset{
		Goal: review.GoalMinutes, MinutesADay: 3, NewADay: 0, ReviewsADay: 0,
	}

	fresh, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	// Ten of them answered this morning, which is a minute of the three.
	morning := s.run(t, getNoon())
	for i := range 10 {
		answer(t, morning, cardID(i), 6*time.Second)
	}
	after, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}

	if after.Points[after.Now.Index].Reviews >= fresh.Points[fresh.Now.Index].Reviews {
		t.Errorf("a day with a minute of it spent draws %v cards and an unspent day %v",
			after.Points[after.Now.Index].Reviews, fresh.Points[fresh.Now.Index].Reviews)
	}
	sat := s.openSessionByPreset(t, getToday(), getNoon(), "Sanskrit.md")
	if got := float64(len(sat.Queue)); got != after.Points[after.Now.Index].Reviews {
		t.Errorf("the session offers %v review cards and the curve draws %v",
			got, after.Points[after.Now.Index].Reviews)
	}
}

// The setting a preset is learned at is a place of the grid, so the figures
// under the mark are the figures of that setting.
//
// The mark's value and the figures under it come from the same grid place: a
// setting of fifteen minutes reads fifteen and one minute reads one.
func TestTheMarkExistsOnTheSettingThePresetContains(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	before := s.run(t, getNoon().AddDate(0, 0, -30))
	for i := range 30 {
		answer(t, before, cardID(i), 6*time.Second)
	}

	for _, minutes := range []int{1, 3, 15, 20, 200} {
		p := review.Preset{
			Goal: review.GoalMinutes, MinutesADay: minutes, NewADay: 8, ReviewsADay: 45,
		}
		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
		if err != nil {
			t.Fatal(err)
		}
		if got.Now.Index < 0 {
			t.Errorf("minutes %d: got.Now.Index = %d, want >= 0", minutes, got.Now.Index)
			continue
		}
		if got.Grid[got.Now.Index] != float64(minutes) {
			t.Errorf("a day of %d minutes is marked at the place drawing %v minutes",
				minutes, got.Grid[got.Now.Index])
		}
	}

	for _, share := range []float64{0.71, 0.87, 0.9, 0.98} {
		p := review.Preset{
			Goal: review.GoalRetention, Retention: share,
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		}
		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
		if err != nil {
			t.Fatal(err)
		}
		if got.Now.Index < 0 || got.Grid[got.Now.Index] != share {
			t.Errorf("a target of %v is marked at place %d, which draws %v",
				share, got.Now.Index, got.Grid[got.Now.Index])
		}
	}
}

// The curve reports why settings schedule no cards.
func TestACurveCarriesTheVerdictOnTheSettingsItWasGeneratedBelow(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	for _, one := range []struct {
		why review.StopReason
		p   review.Preset
	}{
		{review.StoppedNothing, review.Preset{
			Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		}},
		{review.StoppedNoMinutes, review.Preset{
			Goal: review.GoalMinutes, MinutesADay: 0, NewADay: 8, ReviewsADay: 45,
		}},
		{review.StoppedNoCards, review.Preset{
			Goal: review.GoalRetention, Retention: 0.9,
		}},
		{review.StoppedNoDay, review.Preset{Goal: review.GoalDate}},
		{review.StoppedPastDay, review.Preset{
			Goal: review.GoalDate, By: getNoon().AddDate(0, 0, -3).Truncate(24 * time.Hour),
			MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		}},
	} {
		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", one.p)
		if err != nil {
			t.Fatal(err)
		}
		if got.Stops != one.why {
			t.Errorf("%+v draws a curve saying %q, and it schedules nothing for %q",
				one.p, got.Stops, one.why)
		}
	}
}

// A goal keeping no account of what its pace gets through leaves no place of its curve falling
// short. The shortfall of a budget is a line of its own over the curve; a goal of minutes or of
// retention sets no pace per day.
func TestOnlyADateDrawsAPlaceAsFallingShort(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	for _, goal := range []review.Goal{review.GoalMinutes, review.GoalRetention} {
		p := review.Preset{
			Goal: goal, MinutesADay: 20, NewADay: 8, ReviewsADay: 45, Retention: 0.9,
		}

		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
		if err != nil {
			t.Fatal(err)
		}
		for i, one := range got.Points {
			if !one.IsEnough {
				t.Errorf("%s draws place %d as one the budget does not get through", goal, i)
				break
			}
		}
	}
}

// A curve is drawn under the settings a save would take.
//
// A control requests a curve at the value being dragged, and that value is
// written when the drag is released. Settings the writer rejects produce no
// curve.
func TestACurveIsRefusedTheSettingsASaveIsRefused(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 4)
	for _, one := range []struct {
		named  string
		preset review.Preset
	}{
		{"a chance of recall past one", review.Preset{
			Goal: review.GoalRetention, NewADay: 8, ReviewsADay: 45, Retention: 5,
		}},
		{"a chance of recall at nothing", review.Preset{
			Goal: review.GoalRetention, NewADay: 8, ReviewsADay: 45,
		}},
		{"a day longer than one runs", review.Preset{
			Goal: review.GoalMinutes, MinutesADay: 1 << 30, NewADay: 8, ReviewsADay: 45,
		}},
	} {
		_, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", one.preset)
		if !errors.Is(err, review.ErrOutOfBounds) {
			t.Errorf("%s draws a curve, and answered %v", one.named, err)
		}
	}
}

// A build with no index covers no deck and returns ErrNotCarried.
func TestABuildWithNoIndexDrawsNoCurve(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 4)
	noIndex := flashcards.NewListReviewCards(s.env.Ports.Readers, nil, cards.NewRead(s.env.Ports.Readers, nil))
	u := flashcards.NewProjectCurve(noIndex, s.schedules, s.presets, getToday(), newFakeClock(getNoon()))

	p := review.Preset{
		Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}
	if _, err := u.Execute(t.Context(), s.vault, "Sanskrit.md", p); !errors.Is(err, flashcards.ErrNotCarried) {
		t.Errorf("a build with no index answered %v", err)
	}
}

// A curve computes the places of its grid concurrently, and is identical on every evaluation.
// Under the race detector this checks that places share no state. Without it, it checks that the
// result does not depend on the order in which places finish, which varies with the core count.
func TestProjectCurve_IsDeterministic(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 200)
	curves := s.curves(getNoon())
	for _, one := range atOnceGoals() {
		t.Run(one.name, func(t *testing.T) {
			first, err := curves.Execute(t.Context(), s.vault, "Sanskrit.md", one.preset)
			if err != nil {
				t.Fatal(err)
			}
			want := describeCurve(first)
			for again := range 8 {
				got, err := curves.Execute(t.Context(), s.vault, "Sanskrit.md", one.preset)
				if err != nil {
					t.Fatal(err)
				}
				if describeCurve(got) != want {
					t.Fatalf("asking %d times over gives\n%s\nand the first asking gave\n%s",
						again+2, describeCurve(got), want)
				}
			}
		})
	}
}
