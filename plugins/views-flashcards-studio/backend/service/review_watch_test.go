package service

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/shared/netaddr/checkedint"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/api"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/wire/presetwire"
)

func getPointedVault() map[string]string {
	return map[string]string{
		"Term.md": getDeck()["Term.md"],
		"Sanskrit.md": "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n" +
			"new_a_day: 8\nreviews_a_day: 45\n---\n\n# Sanskrit\n",
		"decks/Words.md": "---\ntype: deck\nlinks:\n" +
			"  - to: Sanskrit\n    role: ref\n    type: preset\n---\n" +
			"\n## Leaf mold ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nLeaf mold\n" +
			"\n### Meaning\n\nCompost made of fallen leaves alone\n",
	}
}

func TestWatchCardsDue_ReturnsDailyProgressPerPreset(t *testing.T) {
	handler, target := newAPI(t, getPointedVault())
	v := target[0]

	session := startSession(t, handler, v)
	if len(session.Cards) == 0 {
		t.Fatal("the vault dueTotal nothing to answer")
	}
	card := session.Cards[0]
	if _, err := handler.RecordReview(t.Context(), &api.RecordReviewRequest{
		Vault: string(v.ID), Run: session.Run,
		CardID: card.CardID, Template: card.Template,
		Rating: api.RatingGood, DurationMs: 6000,
	}); err != nil {
		t.Fatal(err)
	}

	presets := front(t, handler).Vaults[0].Presets
	if len(presets) != 1 {
		t.Fatalf("the vault came to %+v, want the one preset", presets)
	}
	one := presets[0]
	if one.Preset != "Sanskrit.md" || one.Reviewed != 1 || one.DurationMs != 6000 {
		t.Errorf("the day came to %+v", one)
	}
	if one.New != 8 || one.Reviews != 45 || one.Minutes != 20 {
		t.Errorf("the day holds %+v", one)
	}
}

// A deck naming no preset comes under the defaults, which is what a vault
// holding no preset at all evaluates to.
func TestADeckNamingNoPresetReachesBelowTheDefaults(t *testing.T) {
	handler, _ := newAPI(t, getDeck())

	presets := front(t, handler).Vaults[0].Presets
	if len(presets) != 1 {
		t.Fatalf("the vault came to %+v, want the defaults alone", presets)
	}
	one, defaults := presets[0], review.NewDefaultPreset()
	if one.Preset != "" || one.Reviewed != 0 {
		t.Errorf("the day came to %+v", one)
	}
	if one.New != checkedint.ClampInt32(defaults.NewADay) || one.Reviews != checkedint.ClampInt32(defaults.ReviewsADay) {
		t.Errorf("the day holds %+v", one)
	}
}

func getTwoPresets() map[string]string {
	return map[string]string{
		"Term.md": getDeck()["Term.md"],
		"Roots.md": "---\ntype: preset\ngoal: retention\nnew_a_day: 1\nreviews_a_day: 0\n" +
			"minutes_a_day: 0\n---\n\n# Roots\n",
		"Mantras.md": "---\ntype: preset\ngoal: retention\nnew_a_day: 2\nreviews_a_day: 0\n" +
			"minutes_a_day: 0\n---\n\n# Mantras\n",
		"decks/Roots.md": "---\ntype: deck\nlinks:\n" +
			"  - to: Roots\n    role: ref\n    type: preset\n---\n" +
			"\n## bhu ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nbhu\n\n### Meaning\n\nto be\n" +
			"\n## gam ^zpqrstvwxy\n\n[[Term]]\n\n### Word\n\ngam\n\n### Meaning\n\nto go\n" +
			"\n## kr ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nkr\n\n### Meaning\n\nto do\n",
		"decks/Mantras.md": "---\ntype: deck\nlinks:\n" +
			"  - to: Mantras\n    role: ref\n    type: preset\n---\n" +
			"\n## one ^m4n5b6v7c8\n\n[[Term]]\n\n### Word\n\ngayatri\n\n### Meaning\n\na meter\n" +
			"\n## two ^q1w2e3r4t5\n\n[[Term]]\n\n### Word\n\nmaha\n\n### Meaning\n\ngreat\n" +
			"\n## three ^y6u7i8o9p0\n\n[[Term]]\n\n### Word\n\nsanti\n\n### Meaning\n\npeace\n",
	}
}

// A session over a vault of two presets is the union of them: each deck is held
// to its own preset's budget, and one preset running out closes its own decks.
func TestASessionOverTwoPresetsIsTheUnionOfTheirBudgets(t *testing.T) {
	handler, target := newAPI(t, getTwoPresets())

	got := make(map[string]int)
	for _, one := range startSession(t, handler, target[0]).Cards {
		got[one.Deck]++
	}
	want := map[string]int{"decks/Roots.md": 1, "decks/Mantras.md": 2}
	for path, cards := range want {
		if got[path] != cards {
			t.Errorf("%s was asked %d cards, want %d", path, got[path], cards)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the session held %v, want %v", got, want)
	}
}

func TestWatchCardsDue_ReturnsSettingsPerPreset(t *testing.T) {
	handler, _ := newAPI(t, getTwoPresets())

	got := make(map[string]int32)
	for _, one := range front(t, handler).Vaults[0].Presets {
		got[one.Preset] = one.New
	}
	want := map[string]int32{"Mantras.md": 2, "Roots.md": 1}
	for path, cards := range want {
		if got[path] != cards {
			t.Errorf("%s holds %d new cards a day, want %d", path, got[path], cards)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the vault came to %v, want %v", got, want)
	}
}

func newDeck(pos string, cards, from int) string {
	out := "---\ntype: deck\n"
	if pos != "" {
		out += "links:\n  - to: " + pos + "\n    role: ref\n    type: preset\n"
	}
	out += "---\n"
	for i := from; i < from+cards; i++ {
		out += fmt.Sprintf(
			"\n## Card %d ^card%06d\n\n[[Term]]\n\n### Word\n\nw%d\n\n### Meaning\n\nm%d\n",
			i, i, i, i)
	}
	return out
}

func getBackloggedVault() map[string]string {
	return map[string]string{
		"Term.md": getDeck()["Term.md"],
		"Steady.md": "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 10\n" +
			"new_a_day: 12\nreviews_a_day: 1\nretention: 0.9\ncounts: cards\n---\n\n# Steady\n",
		"decks/Steady.md": newDeck("Steady", 60, 0),
		"decks/Loose.md":  newDeck("", 20, 1000),
	}
}

// The deck screen and the preset tab are one arithmetic, under every goal. They are called as
// the application calls them: CardsDue for what the decks offer today, Curve for the curve over
// a preset's range, computed for the settings the vault holds. The curve at the preset's setting
// is the day the deck screen offers whenever the control is at today, and the reason a day is
// closed names the budget its own goal steers and no other.
func TestTheDeckScreenAndThePresetTabAgreeBelowEveryGoal(t *testing.T) {
	for _, one := range []struct {
		what      string
		goal      review.Goal
		byDate    time.Time
		closed    review.BudgetName
		never     []review.BudgetName
		learned   review.LearnedRule
		isSameDay bool
	}{
		{
			what: "minutes", goal: review.GoalMinutes,
			closed: review.ClosedMinutes, isSameDay: true,
			never: []review.BudgetName{
				review.ClosedNew, review.ClosedReviews, review.ClosedDate,
			},
		},
		{
			what: "retention", goal: review.GoalRetention,
			closed: review.ClosedNew,
			never:  []review.BudgetName{review.ClosedMinutes, review.ClosedDate},
		},
		{
			what: "a date", goal: review.GoalDate, learned: review.RuleRetention,
			byDate: vaulttest.GetEpoch().AddDate(0, 0, 6), closed: review.ClosedDate, isSameDay: true,
			never: []review.BudgetName{
				review.ClosedNew, review.ClosedReviews, review.ClosedMinutes,
			},
		},
	} {
		t.Run(one.what, func(t *testing.T) {
			handler, target := newAPI(t, getBackloggedVault())
			v := target[0]

			p := readPresetConfig(t, handler, v, "Steady.md")
			p.Goal, p.By = one.goal, one.byDate
			if one.learned != "" {
				p.Rule = one.learned
			}
			writePreset(t, handler, v, "Steady.md", p)

			available := 0
			for _, deck := range getVaultCount(t, handler, v).Decks {
				if deck.Deck == "decks/Steady.md" {
					available = int(deck.Due + deck.New)
				}
			}
			if available == 0 {
				t.Fatal("the deck screen available nothing to compare")
			}

			curveResp := getCurve(t, handler, v, "Steady.md", p)
			pos := curveResp.Now.At
			if pos < 0 {
				t.Fatalf("the preset stands nowhere on its own curve: %+v", curveResp.Now)
			}
			if got := int(curveResp.At[pos].Reviews); one.isSameDay && got != available {
				t.Errorf("the deck screen available %d cards and the tab draws %d", available, got)
			}
			if got := curveResp.At[pos].Closed; !slices.Contains(got, presetwire.ConvertBudgetToWire(one.closed)) {
				t.Errorf("the day closed on %v, want %q among them", got, one.closed)
			}
			for i, point := range curveResp.At {
				for _, never := range one.never {
					if slices.Contains(point.Closed, presetwire.ConvertBudgetToWire(never)) {
						t.Errorf("at %v the day closed on %q, which its goal does not name",
							curveResp.Grid[i], never)
					}
				}
			}
		})
	}
}

// Under a goal of minutes a day long enough for the whole of the material is
// closed by nothing: the material itself ran out, and no card limit is named.
func TestGetCurve_LongDayHasNoClosingLimit(t *testing.T) {
	handler, target := newAPI(t, getBackloggedVault())
	v := target[0]

	curveResp := getCurve(t, handler, v, "Steady.md", readPresetConfig(t, handler, v, "Steady.md"))
	if got := curveResp.At[len(curveResp.At)-1].Closed; len(got) != 0 {
		t.Errorf("the longest day on the range is closed by %q", got)
	}
}

// The day suggested under a goal of minutes is the shortest day that presents every card the
// day holds, on a vault with a backlog. A shorter day is cut short by the clock, so the shortest
// day on the range is never the suggestion for a vault behind on its reviews. A card returning
// within the day is the same card, and its repeated showings exhaust the clock.
func TestTheSuggestedDayIsTheShortestThatAsksEverything(t *testing.T) {
	handler, target := newAPI(t, getLivedVault())
	v := target[0]
	runDays(t, handler, v, 14)
	setNow(handler, getFirstMorning().AddDate(0, 0, 14))

	p := readPresetConfig(t, handler, v, "Sanskrit.md")
	p.Goal = review.GoalMinutes
	writePreset(t, handler, v, "Sanskrit.md", p)

	curveResp := getCurve(t, handler, v, "Sanskrit.md", p)
	pos := int(curveResp.Suggested.At)
	if pos < 0 {
		t.Fatalf("nothing is suggested: %+v", curveResp.Suggested)
	}
	if pos == 0 {
		t.Error("the shortest day on the range is suggested, and this vault is behind")
	}

	whole := curveResp.At[len(curveResp.At)-1].Reviews
	if got := curveResp.At[pos].Reviews; got != whole {
		t.Errorf("the suggested day asks %v cards, and a day of any length asks %v", got, whole)
	}
	if got := curveResp.At[pos].Closed; len(got) != 0 {
		t.Errorf("the suggested day closed on %v, and a day that asks everything closes on nothing",
			got)
	}
	for i := range pos {
		got := curveResp.At[i].Closed
		if !slices.Contains(got, presetwire.ConvertBudgetToWire(review.ClosedMinutes)) {
			t.Errorf("%v minutes a day closed on %v, and %v is suggested",
				curveResp.Grid[i], got, curveResp.Grid[pos])
		}
	}
}

// What is overdue is a fact about the vault, and how long it takes to clear is
// a fact about the setting being chosen.
//
// The overdue count applies across the whole curve and does not change with the goal.
func TestWhatIsOverdueExistsOverTheWholeCurve(t *testing.T) {
	handler, target := newAPI(t, getLivedVault())
	v := target[0]
	runDays(t, handler, v, 14)
	setNow(handler, getFirstMorning().AddDate(0, 0, 14))

	dueTotal := 0
	for _, one := range getVaultCount(t, handler, v).Decks {
		for _, deck := range getUnderSanskrit() {
			if one.Deck == deck {
				dueTotal += int(one.Due)
			}
		}
	}

	p := readPresetConfig(t, handler, v, "Sanskrit.md")
	p.Goal = review.GoalMinutes
	writePreset(t, handler, v, "Sanskrit.md", p)
	byMinutes := getCurve(t, handler, v, "Sanskrit.md", p)

	overdue := int(byMinutes.Overdue)
	if overdue == 0 {
		t.Fatal("got overdue == 0, want overdue > 0 for abandoned vault")
	}
	if overdue > dueTotal {
		t.Errorf("got overdue = %d, want <= %d (deck due count)", overdue, dueTotal)
	}

	// The same vault under another goal is the same backlog.
	p.Goal = review.GoalRetention
	if got := int(getCurve(t, handler, v, "Sanskrit.md", p).Overdue); got != overdue {
		t.Errorf("got overdue = %d for GoalRetention, want %d (from GoalMinutes)", got, overdue)
	}

	// A shorter day is longer about clearing it, or never gets there at all.
	short, long := byMinutes.At[0], byMinutes.At[len(byMinutes.At)-1]
	if long.Clears <= 0 {
		t.Fatalf("the longest day on the range clears the backlog in %d days",
			long.Clears)
	}
	if short.Clears != -1 && short.Clears <= long.Clears {
		t.Errorf("%v minutes a day clears in %d and %v minutes a day in %d",
			byMinutes.Grid[0], short.Clears,
			byMinutes.Grid[len(byMinutes.Grid)-1], long.Clears)
	}
}

// A vault with no review history has nothing overdue.
func TestGetCurve_UnansweredVaultHasNothingOverdue(t *testing.T) {
	handler, target := newAPI(t, getBackloggedVault())
	v := target[0]

	curveResp := getCurve(t, handler, v, "Steady.md", readPresetConfig(t, handler, v, "Steady.md"))
	if got := curveResp.Overdue; got != 0 {
		t.Errorf("got overdue = %d, want 0", got)
	}
	for i, one := range curveResp.At {
		if one.Clears != 0 {
			t.Errorf("at %v minutes a day: got clears = %d, want 0",
				curveResp.Grid[i], one.Clears)
		}
	}
}
