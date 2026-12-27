package flashcards_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// What a day's budget is spent on determines what a count charges, and does not change the
// minutes. A review card already answered in the day returns with no count charge where the
// preset counts cards, and its minutes are charged like every answer, once.
func TestTheMinutesCloseTheDayWhicheverWayThePresetCounts(t *testing.T) {
	t.Parallel()
	for _, counts := range []string{"cards", "shows"} {
		s := openVault(t, vaulttest.Notes{
			"Term.md": vaulttest.NewCardModel("Term", term),
			"On.md": preset("goal: minutes_a_day\nminutes_a_day: 1\n" +
				"new_a_day: 0\nreviews_a_day: 0\ncounts: " + counts + "\n"),
			"decks/On.md": deckOf("On", 40, 0),
		})
		// Every review card answered long enough ago to be due today, at six seconds an
		// answer, so a minute holds ten of them.
		before := s.run(t, getSaturday().AddDate(0, 0, -30))
		for i := range 40 {
			answer(t, before, cardID(i), 6*time.Second)
		}

		elapsed := time.Duration(0)
		request := 0
		for range 4 {
			sat := s.sessionAt(t, getToday(), getSaturday().Add(elapsed))
			if len(sat.Queue) == 0 {
				break
			}
			provided := s.run(t, getSaturday().Add(elapsed))
			for _, one := range sat.Queue {
				answerAgain(t, provided, one.ID.Card, 6*time.Second)
				elapsed += 6 * time.Second
				request++
			}
		}
		if elapsed > 90*time.Second {
			t.Errorf("counting %s, a day of one minute asked %d review cards and ran %v",
				counts, request, elapsed)
		}
	}
}

func (s vaulted) countDayCards(t *testing.T, day review.Day, now time.Time) int {
	t.Helper()
	reviewCards := make(map[review.CardID]bool)
	for range 100 {
		sat := s.sessionAt(t, day, now)
		if len(sat.Queue) == 0 {
			return len(reviewCards)
		}
		record := s.run(t, now)
		for _, one := range sat.Queue {
			took := review.GetDefaultCost().Review
			if one.Schedule.IsNew() {
				took = review.GetDefaultCost().New
			}
			reviewCards[one.ID] = true
			answer(t, record, one.ID.Card, took)
		}
	}
	t.Fatal("the day went on asking and never ran out")
	return 0
}

// theCeiling is the minutes_a_day the presets below ask for.
const theCeiling = 20 * time.Minute

// A goal is a ceiling over every deck the preset schedules.
//
// twenty minutes gets twenty minutes, whether one deck names the preset or
// five do.
func TestAGoalIsACeilingOverEveryDeckOfThePreset(t *testing.T) {
	t.Parallel()
	for _, decks := range []int{1, 2, 5} {
		files := vaulttest.Notes{
			"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
				"new_a_day: 9999\nreviews_a_day: 9999\n---\n\n# Sanskrit\n"),
		}
		for d := range decks {
			deck := "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"
			for i := range 60 {
				deck += fmt.Sprintf(
					"\n## Word %d.%d ^c%02d%06d\n\n[[Term]]\n\n### Word\n\nW\n\n### Meaning\n\nM\n",
					d, i, d, i)
			}
			files[fmt.Sprintf("decks/D%d.md", d)] = vaulttest.NewDeck(deck, vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md"))
		}
		files["Term.md"] = getVault()["Term.md"]

		s := openVault(t, files)
		now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
		if took := s.minutes(t, getToday(), now); took != theCeiling {
			t.Errorf("%d decks: the day ran %v, and the goal asks for %v", decks, took, theCeiling)
		}
	}
}

func (s vaulted) minutes(t *testing.T, day review.Day, now time.Time) time.Duration {
	t.Helper()
	var out time.Duration
	for range 200 {
		sat, err := flashcards.NewSession(
			s.assigning, s.standings, s.schedules,
			s.presets, day, newFakeClock(now),
		).Execute(t.Context(), s.vault, flashcards.Scope{})
		if err != nil || len(sat.Queue) == 0 {
			return out
		}
		record := s.run(t, now)
		for _, one := range sat.Queue {
			cost := review.GetDefaultCost().Review
			if one.Schedule.IsNew() {
				cost = review.GetDefaultCost().New
			}
			out += cost
			answer(t, record, one.ID.Card, cost)
		}
	}
	t.Fatal("the day never ran out")
	return 0
}

// The same ceiling holds when sessions are started deck by deck.
func TestSessionDeckByDeckStaysBelowTheOneCeiling(t *testing.T) {
	t.Parallel()
	files := vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 20\n"+
			"new_a_day: 9999\nreviews_a_day: 9999\n---\n\n# Sanskrit\n"),
		"Term.md": getVault()["Term.md"],
	}
	for d := range 3 {
		deck := "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"
		for i := range 60 {
			deck += fmt.Sprintf(
				"\n## Word %d.%d ^c%02d%06d\n\n[[Term]]\n\n### Word\n\nW\n\n### Meaning\n\nM\n",
				d, i, d, i)
		}
		files[fmt.Sprintf("decks/D%d.md", d)] = vaulttest.NewDeck(deck, vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md"))
	}

	s := openVault(t, files)
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
	var out time.Duration
	for d := range 3 {
		cardScope := flashcards.Scope{Deck: fmt.Sprintf("decks/D%d.md", d)}
		for range 200 {
			sat, err := flashcards.NewSession(
				s.assigning, s.standings, s.schedules,
				s.presets, getToday(), newFakeClock(now),
			).Execute(t.Context(), s.vault, cardScope)
			if err != nil || len(sat.Queue) == 0 {
				break
			}
			record := s.run(t, now)
			for _, one := range sat.Queue {
				cost := review.GetDefaultCost().Review
				if one.Schedule.IsNew() {
					cost = review.GetDefaultCost().New
				}
				out += cost
				answer(t, record, one.ID.Card, cost)
			}
		}
		if out > theCeiling {
			t.Fatalf("after deck %d the day has run %v, and the goal asks for %v",
				d, out, theCeiling)
		}
	}
	if out != theCeiling {
		t.Errorf("deck by deck the day ran %v, and the goal asks for %v", out, theCeiling)
	}
}

// One deck is handed no more than the whole day is.
//
// A preset is the scope of its own budget, and entering one of its decks does
// not open a budget of that deck's own.
func TestOneDeckIsHandedNoMoreThanTheDayContains(t *testing.T) {
	t.Parallel()
	files := vaulttest.Notes{
		"Sanskrit.md": vaulttest.NewPreset("Sanskrit", "---\ntype: preset\ngoal: retention\nnew_a_day: 30\n"+
			"reviews_a_day: 30\nretention: 0.9\n---\n\n# Sanskrit\n"),
		"Term.md": getVault()["Term.md"],
	}
	for d := range 3 {
		deck := "---\ntype: deck\nlinks:\n  - to: Sanskrit\n    role: ref\n    type: preset\n---\n"
		for i := range 40 {
			deck += fmt.Sprintf(
				"\n## Word %d.%d ^c%02d%06d\n\n[[Term]]\n\n### Word\n\nW\n\n### Meaning\n\nM\n",
				d, i, d, i)
		}
		files[fmt.Sprintf("decks/D%d.md", d)] = vaulttest.NewDeck(deck, vaulttest.NewPresetLink("Sanskrit", "Sanskrit.md"))
	}

	s := openVault(t, files)
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
	runSession := func(scope flashcards.Scope) flashcards.SessionResult {
		sat, err := flashcards.NewSession(
			s.assigning, s.standings, s.schedules,
			s.presets, getToday(), newFakeClock(now),
		).Execute(t.Context(), s.vault, scope)
		if err != nil {
			t.Fatal(err)
		}
		return sat
	}

	whole := 0
	for _, target := range byDeck(runSession(flashcards.Scope{})) {
		whole += target
	}
	if whole != 30 {
		t.Errorf("the whole vault passes %d review cards, and the day holds 30", whole)
	}
	for d := range 3 {
		deck := fmt.Sprintf("decks/D%d.md", d)
		if got := len(runSession(flashcards.Scope{Deck: deck}).Queue); got > 30 {
			t.Errorf("%s alone passes %d review cards, and the day holds 30", deck, got)
		}
	}
}

func getWhen() time.Time {
	return time.Date(2026, 3, 2, 12, 0, 0, 0, time.Local)
}

// counts is a preset whose day is closed by a count of new cards.
const counts = "goal: retention\nnew_a_day: 30\nreviews_a_day: 0\n"

func deckAt(pos int) string { return fmt.Sprintf("decks/D%d.md", pos) }

func newDeckVault(tb testing.TB, front string, decks ...int) vaulted {
	tb.Helper()
	files := vaulttest.Notes{"Term.md": vaulttest.NewCardModel("Term", term), "Steady.md": preset(front)}
	for item, cards := range decks {
		files[deckAt(item)] = deckOf("Steady", cards, item*1000)
	}
	return openVault(tb, files)
}

func (s vaulted) rows(t *testing.T, now time.Time) map[string]int {
	t.Helper()
	out, err := s.newCountCardsDueAt(getToday(), newFakeClock(now)).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	target := make(map[string]int, len(out.Decks))
	for _, one := range out.Decks {
		target[one.Deck] = one.Due + one.New
	}
	return target
}

func (s vaulted) pressDeck(t *testing.T, now time.Time, deck string) int {
	t.Helper()
	sat, err := s.openSession(t, getToday(), now, flashcards.Scope{Deck: deck})
	if err != nil {
		t.Fatal(err)
	}
	return len(sat.Queue)
}

func (s vaulted) reviewDeckSession(t *testing.T, now time.Time, deck string) int {
	t.Helper()
	reviewCards := make(map[review.CardID]bool)
	for range 100 {
		sat, err := s.openSession(t, getToday(), now, flashcards.Scope{Deck: deck})
		if err != nil {
			t.Fatal(err)
		}
		if len(sat.Queue) == 0 {
			return len(reviewCards)
		}
		record := s.run(t, now)
		for _, one := range sat.Queue {
			took := review.GetDefaultCost().Review
			if one.Schedule.IsNew() {
				took = review.GetDefaultCost().New
			}
			reviewCards[one.ID] = true
			answer(t, record, one.ID.Card, took)
		}
	}
	t.Fatal("the deck went on asking and never ran out")
	return 0
}
