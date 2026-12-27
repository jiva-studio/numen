package flashcards_test

import (
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/projection"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

func newStudiedNotes(cards int) vaulttest.Notes {
	deck := "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"
	for i := range cards {
		deck += fmt.Sprintf(
			"\n## Word %d ^card%06d\n\n[[Term]]\n\n### Word\n\nWord %d\n\n### Meaning\n\nMeaning %d\n",
			i, i, i, i)
	}
	return vaulttest.Notes{
		"Term.md": getVault()["Term.md"],
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
			"new_a_day: 8\nreviews_a_day: 45\nretention: 0.87\n---\n\n# Sanskrit\n"),
		"decks/Roots.md": vaulttest.NewDeck(deck, vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md")),
		"decks/Other.md": vaulttest.NewDeck("---\ntype: deck\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n\n### Meaning\n\nLeaves\n"),
	}
}

func newReviewedVault(t *testing.T, cards int) vaulted {
	t.Helper()
	s := openVault(t, newStudiedNotes(cards))
	for _, days := range []int{150, 120, 90} {
		record := s.run(t, getNoon().AddDate(0, 0, -days))
		for i := range min(cards, 12) {
			took := 4 * time.Second
			if i%7 == 0 {
				took = 50 * time.Second
			}
			answer(t, record, cardID(i), took)
		}
	}
	return s
}

func (s vaulted) curves(now time.Time) flashcards.ProjectCurve {
	u := flashcards.NewProjectCurve(
		s.standings, s.schedules, s.presets,
		getToday(), newFakeClock(now),
	)
	u.Cores = runtime.GOMAXPROCS(0)
	return u
}

func getNoon() time.Time {
	return time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
}

// A control requests one curve per position while it is dragged, and none of
// those requests writes anything.
func TestACurveWritesNoScheduleCache(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	if _, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p); err != nil {
		t.Fatal(err)
	}
	if raw, err := s.schedules.Cache.Read(t.Context(), s.vault.ID); err == nil {
		t.Errorf("a curve wrote a cache of %d bytes", len(raw))
	}
}

// The whole range of the goal is worked out in one pass: a control moving over
// it reads a finished array and computes nothing.
func TestTheCurveOfMinutesCoversTheWholeRange(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grid) != flashcards.Points || len(got.Points) != flashcards.Points {
		t.Fatalf("the curve has %d places and %d values", len(got.Grid), len(got.Points))
	}
	for i := 1; i < len(got.Grid); i++ {
		if got.Grid[i] <= got.Grid[i-1] {
			t.Fatalf("the grid runs %v then %v", got.Grid[i-1], got.Grid[i])
		}
		if got.Points[i].Reviews < got.Points[i-1].Reviews {
			t.Errorf("a longer day answers %v, a shorter one %v",
				got.Points[i].Reviews, got.Points[i-1].Reviews)
		}
		if got.Points[i].Due > got.Points[i-1].Due {
			t.Errorf("a longer day leaves %d due, a shorter one %d",
				got.Points[i].Due, got.Points[i-1].Due)
		}
	}
	inRange(t, got, "now", "suggested")
	if got.Points[len(got.Points)-1].Due != 0 {
		t.Errorf("the longest day on the grid still leaves %d due", got.Points[len(got.Points)-1].Due)
	}
}

// The suggestion of a curve of minutes is the first grid place whose minutes do
// not close: the shortest day that presents every card the day holds.
func TestTheShortestDayThatAsksEverythingIsSuggested(t *testing.T) {
	t.Parallel()
	// A vault deep enough that the short days of the grid are cut short by the
	// clock and the long ones are not.
	s := newReviewedVault(t, 200)
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	want := projection.GetOutsideGrid()
	for i, one := range got.Points {
		if len(one.Closed) == 0 {
			want = flashcards.CurvePoint{Index: i, Value: got.Grid[i]}
			break
		}
	}
	if want.Index <= 0 || want.Index >= len(got.Points)-1 {
		t.Fatalf("the first place asking everything the day holds is %d of %d",
			want.Index, len(got.Points))
	}
	if got.Suggested != want {
		t.Errorf("%+v is suggested, and the shortest day asking everything is %+v",
			got.Suggested, want)
	}
	for i, before := range got.Points[:want.Index] {
		if !before.Closed.Has(projection.ClosedMinutes) {
			t.Errorf("a day of %v minutes was closed by %v, want the minutes", got.Grid[i], before.Closed)
		}
	}
	if suggested, longest := got.Points[want.Index].Reviews, got.Points[len(got.Points)-1].Reviews; suggested != longest {
		t.Errorf("the suggested day has %v cards and the longest day %v", suggested, longest)
	}
}

// Higher target retention increases daily review requirements.
func TestTheCurveOfRetentionCoversTheWholeRange(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalRetention, Retention: 0.87, MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grid) != flashcards.Points {
		t.Fatalf("the curve has %d places", len(got.Grid))
	}
	if got.Grid[0] != review.GetRetentionBounds().Min ||
		got.Grid[len(got.Grid)-1] != review.GetRetentionBounds().Max {
		t.Errorf("the grid runs from %v to %v", got.Grid[0], got.Grid[len(got.Grid)-1])
	}
	for i := 1; i < len(got.Points); i++ {
		if got.Points[i].Minutes < got.Points[i-1].Minutes-1e-9 {
			t.Errorf("a target of %v costs %v minutes, one of %v costs %v",
				got.Grid[i], got.Points[i].Minutes, got.Grid[i-1], got.Points[i-1].Minutes)
		}
	}
	inRange(t, got, "now")

	if got.Suggested != projection.GetOutsideGrid() {
		t.Errorf("a target of %v is suggested, and this goal points at none",
			got.Suggested.Value)
	}
	// What the cost buys climbs the whole range, and peaks at the far end of it.
	least, most := got.Points[0].Retained, got.Points[len(got.Points)-1].Retained
	if most <= least {
		t.Errorf("the easiest target retains %v and the hardest %v", least, most)
	}
}

func TestTheCurveOfRetentionIsFlatWhenOneShowingADayBinds(t *testing.T) {
	t.Parallel()
	s := openVault(t, newStudiedNotes(200))
	record := s.run(t, getNoon().AddDate(0, 0, -90))
	for i := range 120 {
		answer(t, record, cardID(i), 4*time.Second)
	}
	p := review.Preset{
		Goal: review.GoalRetention, Retention: 0.87, NewADay: 12, ReviewsADay: 1, Counts: review.BudgetUnitShows,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	least := got.Points[0].Minutes
	if least <= 0 {
		t.Fatalf("the lowest target costs %v minutes a day", least)
	}
	for i, one := range got.Points {
		if one.Minutes != least {
			t.Errorf("a target of %v costs %v minutes, want the %v of every target", got.Grid[i], one.Minutes, least)
		}
	}
}

// A date goal range runs from tomorrow past the target date.
func TestTheCurveOfADateRunsPastTheDayNamed(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 20).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		// A review card sent away for three weeks, so the days near the left of
		// the range cannot learn one and the days to the right can.
		Rule: review.RuleInterval, Interval: 21, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grid) != len(got.Days) || len(got.Grid) != len(got.Points) {
		t.Fatalf("%d places, %d days, %d values", len(got.Grid), len(got.Days), len(got.Points))
	}
	if len(got.Grid) < 2 {
		t.Fatalf("the curve has %d places", len(got.Grid))
	}
	// Tomorrow, because a date of today is no period at all.
	if got.Grid[0] != 1 {
		t.Errorf("the curve begins %v days off", got.Grid[0])
	}
	if last := got.Grid[len(got.Grid)-1]; last <= 20 {
		t.Errorf("the curve runs to %v days off, and the day named is 20 off", last)
	}
	if got.Now.Value != 20 || got.Now.Day != p.By.Format(review.DayLayout) {
		t.Errorf("got.Now = %+v, want value 20, day %s", got.Now, p.By.Format(review.DayLayout))
	}
	if got.Now.Index <= 0 || got.Now.Index >= len(got.Grid)-1 {
		t.Errorf("got.Now.Index = %d, want inside range (0, %d)",
			got.Now.Index, len(got.Grid)-1)
	}

	for i := 1; i < len(got.Points); i++ {
		was, now := got.Points[i-1], got.Points[i]
		// Where a day is out of reach the pace is the whole material at once,
		// which is the same pace at every such day, and what separates their
		// costs is how many days of review each is averaged over.
		if now.Short == 0 && was.Short == 0 && now.Minutes > was.Minutes {
			t.Errorf("%s wants %v minutes a day and %s, a day earlier, wants %v",
				got.Days[i], now.Minutes, got.Days[i-1], was.Minutes)
		}
		if now.Share < was.Share-1e-9 {
			t.Errorf("%s gets through %v and %s, a day earlier, gets through %v",
				got.Days[i], now.Share, got.Days[i-1], was.Share)
		}
	}
	inRange(t, got, "now", "suggested")
}

// More days to do the same material in is never more minutes a day: the date
// paces the material, so a nearer day is a dearer one.
//
// The pace thins only for days a pace can reach. A day out of reach schedules
// the whole material at once regardless of the date.
func TestTheMinutesOfADateFallAsTheDaysGrow(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 20).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
		// A review card sent away for three weeks, so a day of the range pays for
		// the reviews that get it there and not for the one that begins it.
		Rule: review.RuleInterval, Interval: 21, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}

	for i, one := range got.Points {
		if one.Minutes <= 0 {
			t.Errorf("%s wants %v minutes a day, and no day is got through for nothing",
				got.Days[i], one.Minutes)
		}
		if i > 0 && one.Short == 0 && got.Points[i-1].Short == 0 &&
			one.Minutes > got.Points[i-1].Minutes {
			t.Errorf("%s wants %v minutes a day and %s, a day earlier, wants %v",
				got.Days[i], one.Minutes, got.Days[i-1], got.Points[i-1].Minutes)
		}
	}
	// The range contains both regimes, so the decrease is asserted for a pace that
	// thins and not for one that is constant.
	if got.Points[0].Short == 0 || got.Points[len(got.Points)-1].Short != 0 {
		t.Errorf("the range leaves %d review cards short at one end and %d at the other",
			got.Points[0].Short, got.Points[len(got.Points)-1].Short)
	}
	if got.Points[0].Minutes <= got.Points[len(got.Points)-1].Minutes {
		t.Errorf("the first day wants %v minutes a day and the last wants %v",
			got.Points[0].Minutes, got.Points[len(got.Points)-1].Minutes)
	}
}

// A date paces its contents, so no day of the range is out of reach and the
// material is through by the day the preset aims at. The card counts learned
// beside the date take no part in it.
func TestADateIsMetAtWhateverItCosts(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, 25).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 1, ReviewsADay: 45,
		// A review card with a three-week interval, which a range of twenty-five days
		// accommodates and the short end of the range does not.
		Rule: review.RuleInterval, Interval: 21, Retention: 0.9,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	for i, one := range got.Points {
		if !one.IsEnough {
			t.Errorf("%s is out of reach at %+v, and a date paces what it holds",
				got.Days[i], one)
		}
	}
	if got.Now.Index < 0 {
		t.Fatalf("the preset stands nowhere on its own curve: %+v", got.Now)
	}
	currentPoint := got.Points[got.Now.Index]
	if currentPoint.Share < 1 || !currentPoint.IsEnough || currentPoint.Short != 0 {
		t.Errorf("currentPoint: got Share=%v, IsEnough=%v, Short=%d; want Share>=1, IsEnough=true, Short=0",
			currentPoint.Share, currentPoint.IsEnough, currentPoint.Short)
	}
	if got.Suggested == projection.GetOutsideGrid() {
		t.Error("no day is suggested, and the day it aims at is through the material")
	}
}

// A day that has passed is a preset scheduling nothing, and there is no curve
// over it.
func TestADayThatHasPassedHasNoCurve(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 4)
	p := review.Preset{
		Goal: review.GoalDate, By: getNoon().AddDate(0, 0, -3).Truncate(24 * time.Hour),
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}

	got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Grid) != 0 || got.Now != projection.GetOutsideGrid() || got.Suggested != projection.GetOutsideGrid() {
		t.Errorf("curve = %+v, want nothing", got)
	}
}

// The load of each weekday and an even load are projected, so the curve at the
// preset's own setting is computed with them applied.
func TestTheCurveIsWorkedOutWithTheLoadAndAnEvenLoad(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{
		Goal: review.GoalRetention, Retention: 0.9,
		MinutesADay: 20, NewADay: 8, ReviewsADay: 45,
	}

	flat, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	light, even := p, p
	light.Load = map[time.Weekday]int{time.Wednesday: 50, time.Sunday: 0}
	even.IsEvenLoad = true

	for name, one := range map[string]review.Preset{"a light week": light, "an even load": even} {
		got, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", one)
		if err != nil {
			t.Fatal(err)
		}
		inRange(t, got, "now")
		if got.Now.Index != flat.Now.Index {
			t.Fatalf("%s: got.Now.Index = %d, want %d",
				name, got.Now.Index, flat.Now.Index)
		}
		one, was := got.Points[got.Now.Index], flat.Points[flat.Now.Index]
		if one.Reviews == was.Reviews && one.Minutes == was.Minutes &&
			one.Retained == was.Retained {
			t.Errorf("%s: got point %+v, want different from flat %+v",
				name, one, was)
		}
	}
}

// A curve is over the cards of the decks pointing at this preset, and no
// others. The vault's other deck is another preset's business.
func TestACurveIsOverTheDecksPointingAtThePreset(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 30)
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	mine, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	rest, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "", p)
	if err != nil {
		t.Fatal(err)
	}

	// The preset's decks and the deck naming no preset hold different cards, so the
	// load yields different review counts at the first point.
	if mine.Points[0].Reviews <= rest.Points[0].Reviews {
		t.Errorf("the preset's deck answers %v a day and the deck naming none answers %v",
			mine.Points[0].Reviews, rest.Points[0].Reviews)
	}
}

// A curve carries the number of review cards under the preset, so a preset whose
// decks hold nothing is distinguishable from one no deck points at.
func TestACurveCarriesTheReviewCardsBelowThePreset(t *testing.T) {
	t.Parallel()
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	s := newReviewedVault(t, 30)
	full, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if full.Decks != 1 || full.Cards != 30 {
		t.Errorf("got Decks = %d, Cards = %d; want Decks = 1, Cards = 30",
			full.Decks, full.Cards)
	}

	empty := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Sanskrit.md":    preset("new_a_day: 8\nreviews_a_day: 45\n"),
		"decks/Roots.md": deckOf("Sanskrit", 0, 0),
	})
	bare, err := empty.curves(getNoon()).Execute(t.Context(), empty.vault, "Sanskrit.md", p)
	if err != nil {
		t.Fatal(err)
	}
	if bare.Decks != 1 || bare.Cards != 0 {
		t.Errorf("got Decks = %d, Cards = %d; want Decks = 1, Cards = 0",
			bare.Decks, bare.Cards)
	}
}

// A curve is never written to the vault: it is displayed beside a control, and
// the control writes the value that is set.
func TestWorkingOutACurveWritesNothingToTheVault(t *testing.T) {
	t.Parallel()
	s := newReviewedVault(t, 4)
	before := read(t, s.vault, "Sanskrit.md")
	deck := read(t, s.vault, "decks/Roots.md")
	p := review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45}

	if _, err := s.curves(getNoon()).Execute(t.Context(), s.vault, "Sanskrit.md", p); err != nil {
		t.Fatal(err)
	}
	if now := read(t, s.vault, "Sanskrit.md"); now != before {
		t.Errorf("the preset was written\n was %q\n now %q", before, now)
	}
	if now := read(t, s.vault, "decks/Roots.md"); now != deck {
		t.Error("the deck was written")
	}
}

func inRange(t *testing.T, c flashcards.Curve, names ...string) {
	t.Helper()
	marks := map[string]flashcards.CurvePoint{"now": c.Now, "suggested": c.Suggested}
	for _, name := range names {
		if marks[name] == projection.GetOutsideGrid() {
			t.Errorf("point %s: got OutsideGrid, want valid index in grid of len %d", name, len(c.Grid))
		}
	}
	for name, mark := range marks {
		if mark == projection.GetOutsideGrid() {
			continue
		}
		if mark.Index < 0 || mark.Index >= len(c.Grid) {
			t.Errorf("the %s mark is at place %d of %d", name, mark.Index, len(c.Grid))
			continue
		}
		// A mark references a grid place, so the figures displayed under it are the
		// figures of the setting the mark represents.
		if mark.Value != c.Grid[mark.Index] {
			t.Errorf("the %s mark is at %v and the place it names is %v",
				name, mark.Value, c.Grid[mark.Index])
		}
		if c.Goal == projection.GoalDate && !strings.Contains(mark.Day, "-") {
			t.Errorf("the %s mark names no day: %q", name, mark.Day)
		}
	}
}
