package flashcards_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// term is the one card model the budgeted vaults are cut by: one review card, so a card
// is a review card.
const term = "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n" +
	"\n## Say it\n\n### Front\n\n{{Word}}\n\n### Back\n\n{{Meaning}}\n"

func preset(front string) vaulttest.Note {
	if !strings.Contains(front, "goal:") {
		front = "goal: retention\n" + front
	}
	return vaulttest.NewPreset("A preset", "---\ntype: preset\n"+front+"---\n\n# A preset\n")
}

func deckOf(pos string, cards int, from int) vaulttest.Note {
	var naming []string
	if pos != "" {
		naming = append(naming, pos)
	}
	return deckNaming(naming, cards, from)
}

func deckNaming(pos []string, cards int, from int) vaulttest.Note {
	links := make([]domain.ResolvedLink, 0, len(pos))
	out := "---\ntype: deck\n"
	if len(pos) > 0 {
		out += "links:\n"
		for _, one := range pos {
			out += "  - to: " + one + "\n    role: ref\n    type: preset\n"
			links = append(links, vaulttest.NewPresetLink(one, one+".md"))
		}
	}
	out += "---\n"
	for i := range cards {
		id := fmt.Sprintf("card%06d", from+i)
		out += fmt.Sprintf(
			"\n## Card %d ^%s\n\n[[Term]]\n\n### Word\n\nw%d\n\n### Meaning\n\nm%d\n",
			from+i, id, from+i, from+i)
	}
	return vaulttest.NewDeck(out, links...)
}

func (s vaulted) sessionAt(t *testing.T, day review.Day, now time.Time) flashcards.SessionResult {
	t.Helper()
	sat, err := flashcards.NewSession(
		s.assigning, s.standings, s.schedules,
		s.presets, day, newFakeClock(now),
	).Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	return sat
}

func byDeck(sat flashcards.SessionResult) map[string]int {
	out := make(map[string]int)
	for _, one := range sat.Queue {
		out[one.Deck]++
	}
	return out
}

func unseen(sat flashcards.SessionResult) int {
	out := 0
	for _, one := range sat.Queue {
		if one.Schedule.IsNew() {
			out++
		}
	}
	return out
}

func cardID(pos int) string { return fmt.Sprintf("card%06d", pos) }

// Each preset turns its own minutes into a count from its own answer times, so
// two presets of the same day hold as many cards as their cards cost.
func TestEachPresetIsCostedFromItsOwnAnswers(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Slow.md":        preset("goal: minutes_a_day\nnew_a_day: 10\nminutes_a_day: 1\n"),
		"Quick.md":       preset("goal: minutes_a_day\nnew_a_day: 10\nminutes_a_day: 1\n"),
		"decks/Slow.md":  deckOf("Slow", 20, 0),
		"decks/Quick.md": deckOf("Quick", 20, 100),
	})

	// What each preset's cards have cost. Twelve review cards of each answered
	// three times over two months is a history long enough to say what both
	// kinds of answer take.
	for _, days := range []int{90, 80, 75} {
		before := s.run(t, getSaturday().AddDate(0, 0, -days))
		for i := range 12 {
			answer(t, before, cardID(i), 20*time.Second)
			answer(t, before, cardID(100+i), 4*time.Second)
		}
	}

	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	// Twelve due review cards in each deck. One minute pays for three of the slow
	// ones, or all twelve of the quick ones plus three new cards.
	if got["decks/Slow.md"] != 3 {
		t.Errorf("the slow cards were asked %d in a minute, want 3", got["decks/Slow.md"])
	}
	if got["decks/Quick.md"] != 15 {
		t.Errorf("the quick cards were asked %d in a minute, want 15", got["decks/Quick.md"])
	}
}

// The day of the week a budget is read from is the review day, and the small
// hours of the morning belong to the previous review day.
func TestALightDayIsReadOffTheReviewDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Light.md": preset(
			"new_a_day: 8\nreviews_a_day: 0\nminutes_a_day: 0\nload: {sat: 50}\n"),
		"decks/Light.md": deckOf("Light", 20, 0),
	})

	for _, one := range []struct {
		targetTime time.Time
		cards      int
	}{
		// Two in the morning of the Saturday is the Friday's review day, which
		// carries the whole of the load.
		{time.Date(2026, 9, 5, 2, 0, 0, 0, time.Local), 8},
		// And two in the morning of the Sunday is the half Saturday itself.
		{time.Date(2026, 9, 6, 2, 0, 0, 0, time.Local), 4},
	} {
		got := byDeck(s.sessionAt(t, getToday(), one.targetTime))["decks/Light.md"]
		if got != one.cards {
			t.Errorf("at %v the deck was asked %d cards, want %d", one.targetTime, got, one.cards)
		}
	}
}

// A preset aiming at a day schedules through the whole of that review day, and
// stops when the next one opens.
func TestAPresetPastTheDayItAimsAtSchedulesNothing(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"By.md": preset("goal: by_date\nby_date: 2026-09-05\n" +
			"new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/By.md": deckOf("By", 20, 0),
	})

	for _, one := range []struct {
		targetTime time.Time
		cards      int
	}{
		// The last day of it holds all the material still to begin.
		{time.Date(2026, 9, 5, 10, 0, 0, 0, time.Local), 20},
		// The small hours after it are still the day it aims at.
		{time.Date(2026, 9, 6, 2, 0, 0, 0, time.Local), 20},
		{time.Date(2026, 9, 6, 10, 0, 0, 0, time.Local), 0},
	} {
		got := byDeck(s.sessionAt(t, getToday(), one.targetTime))["decks/By.md"]
		if got != one.cards {
			t.Errorf("at %v the deck was asked %d cards, want %d", one.targetTime, got, one.cards)
		}
	}
}

// A second session of the same day takes up where the first left off: what was
// answered since the day opened is off the day's budget.
func TestASecondSessionConsumesUpWhereTheFirstLeftOff(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":       vaulttest.NewCardModel("Term", term),
		"Five.md":       preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Five.md": deckOf("Five", 20, 0),
	})
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 5 {
		t.Fatalf("the morning was asked %d new cards, want 5", got)
	}

	morning := s.run(t, getSaturday())
	for i := range 3 {
		answer(t, morning, cardID(i), 6*time.Second)
	}

	if got := unseen(s.sessionAt(t, getToday(), getSaturday().Add(2*time.Hour))); got != 2 {
		t.Errorf("the evening was asked %d new cards, want 2", got)
	}
}

// A card the day has already charged for comes round again for nothing under
// `counts: cards`, and spends the budget again under `counts: shows`.
func TestSession_CountsCardsOrShowsForRepeatedCard(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		counts string
		cards  int
	}{{"cards", 2}, {"shows", 0}} {
		s := openVault(t, vaulttest.Notes{
			"Term.md": vaulttest.NewCardModel("Term", term),
			"Two.md": preset("counts: " + one.counts +
				"\nnew_a_day: 0\nreviews_a_day: 2\nminutes_a_day: 0\n"),
			"decks/Two.md": deckOf("Two", 2, 0),
		})

		// Both cards were answered long enough ago to be due today.
		before := s.run(t, getSaturday().AddDate(0, 0, -30))
		answer(t, before, cardID(0), 6*time.Second)
		answer(t, before, cardID(1), 6*time.Second)

		// The first card is shown nine times in one session.
		morning := s.run(t, getSaturday())
		for range 9 {
			answerAgain(t, morning, cardID(0), 4*time.Second)
		}

		got := byDeck(s.sessionAt(t, getToday(), getSaturday().Add(2*time.Hour)))["decks/Two.md"]
		if got != one.cards {
			t.Errorf("counting in %s the evening was asked %d cards, want %d",
				one.counts, got, one.cards)
		}
	}
}

// A review card answered in an earlier session today is free when it comes round
// in a later one under `counts: cards`, and is charged again under
// `counts: shows`.
func TestACardTheDayHasChargedIsFreeInALaterSession(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		counts string
		cards  int
	}{{"cards", 1}, {"shows", 0}} {
		s := openVault(t, vaulttest.Notes{
			"Term.md": vaulttest.NewCardModel("Term", term),
			"One.md": preset("counts: " + one.counts +
				"\nnew_a_day: 0\nreviews_a_day: 1\nminutes_a_day: 0\n"),
			"decks/One.md": deckOf("One", 2, 0),
		})

		before := s.run(t, getSaturday().AddDate(0, 0, -30))
		answer(t, before, cardID(0), 6*time.Second)
		answer(t, before, cardID(1), 6*time.Second)

		answerAgain(t, s.run(t, getSaturday()), cardID(0), 4*time.Second)

		got := byDeck(s.sessionAt(t, getToday(), getSaturday().Add(2*time.Hour)))["decks/One.md"]
		if got != one.cards {
			t.Errorf("counting in %s the evening was asked %d cards, want %d",
				one.counts, got, one.cards)
		}
	}
}

// A day's cards are counted in cards: three new cards that each take three
// steps to settle are the three the day holds, and no fourth is begun.
func TestADaysCardsAreCountedInCardsAndNotShows(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Three.md":       preset("new_a_day: 3\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Three.md": deckOf("Three", 6, 0),
	})
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 3 {
		t.Fatalf("the morning was asked %d new cards, want 3", got)
	}

	morning := s.run(t, getSaturday())
	for i := range 3 {
		for range 3 {
			answerAgain(t, morning, cardID(i), 4*time.Second)
		}
	}

	sat := s.sessionAt(t, getToday(), getSaturday().Add(2*time.Hour))
	if got := byDeck(sat)["decks/Three.md"]; got != 3 {
		t.Errorf("the evening was asked %d cards, want the three the day began", got)
	}
	if got := unseen(sat); got != 0 {
		t.Errorf("the evening began %d cards the day had no room for", got)
	}
}

// Each preset holds its own decks to its own budget, and one preset running out
// leaves the others where they were.
func TestTwoPresetsInOneSessionKeepTheirOwnBudgets(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":       vaulttest.NewCardModel("Term", term),
		"Few.md":        preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"Many.md":       preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Few.md":  deckOf("Few", 10, 0),
		"decks/Many.md": deckOf("Many", 10, 100),
	})

	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	want := map[string]int{"decks/Few.md": 2, "decks/Many.md": 5}
	for deck, cards := range want {
		if got[deck] != cards {
			t.Errorf("%s was asked %d cards, want %d", deck, got[deck], cards)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the session held %v, want %v", got, want)
	}
}

// A preset of no cards a day schedules nothing, and every deck pointing at it
// is empty for the day. A deck scheduled by another preset is untouched.
func TestAPresetOfNoCardsADaySchedulesNothing(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":          vaulttest.NewCardModel("Term", term),
		"Paused.md":        preset("new_a_day: 0\nreviews_a_day: 0\n"),
		"decks/Paused.md":  deckOf("Paused", 6, 0),
		"decks/Running.md": deckOf("", 6, 100),
	})

	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	if got["decks/Paused.md"] != 0 {
		t.Errorf("a paused preset was asked %d cards", got["decks/Paused.md"])
	}
	if got["decks/Running.md"] != 6 {
		t.Errorf("the deck beside it was asked %d cards, want 6", got["decks/Running.md"])
	}
}

// A day the preset gives half the load carries half the cards, and a preset
// naming that day nothing carries all of them on it.
func TestALightDaySplitsTheDaysCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Light.md": preset(
			"new_a_day: 8\nreviews_a_day: 0\nminutes_a_day: 0\nload: {sat: 50}\n"),
		"Plain.md":       preset("new_a_day: 8\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Light.md": deckOf("Light", 10, 0),
		"decks/Plain.md": deckOf("Plain", 10, 100),
	})

	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	if got["decks/Light.md"] != 4 {
		t.Errorf("a light Saturday was asked %d cards, want 4", got["decks/Light.md"])
	}
	if got["decks/Plain.md"] != 8 {
		t.Errorf("the same Saturday under the whole load was asked %d cards, want 8",
			got["decks/Plain.md"])
	}
}

// Under a goal of minutes the minutes close the day: a day of one minute holds
// three answers at the twenty seconds a new card costs.
func TestTheMinutesCloseTheDayBelowAGoalOfMinutes(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Short.md":       preset("goal: minutes_a_day\nnew_a_day: 10\nminutes_a_day: 1\n"),
		"decks/Short.md": deckOf("Short", 10, 0),
	})

	target := int(time.Minute / review.GetDefaultCost().New)
	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	if got["decks/Short.md"] != target {
		t.Errorf("a day of one minute was asked %d cards, want %d", got["decks/Short.md"], target)
	}
}

// The goal names the budget that closes the day, and every other budget takes
// no part: moved to either end of what a preset may hold, a budget the goal
// does not name leaves the day asking the same cards.
func TestTheBudgetTheGoalDoesNotNameMovesNothing(t *testing.T) {
	t.Parallel()
	for _, one := range []struct {
		what  string
		goal  string
		aside []string
		cards int
	}{
		// A minute of twenty-second cards is three of them.
		{"minutes", "goal: minutes_a_day\nminutes_a_day: 1\n", []string{
			"new_a_day: 0\nreviews_a_day: 0\n",
			"new_a_day: 9999\nreviews_a_day: 9999\n",
		}, 3},
		// Four new cards a day.
		{"retention", "goal: retention\nnew_a_day: 4\nreviews_a_day: 0\n", []string{
			"minutes_a_day: 0\n",
			"minutes_a_day: 1440\n",
		}, 4},
		// Forty cards over the ten days to the day it aims at, under a rule the
		// ten days can meet.
		{"a date", "goal: by_date\nby_date: 2026-09-14\nlearned: retention\n", []string{
			"new_a_day: 0\nreviews_a_day: 0\nminutes_a_day: 0\n",
			"new_a_day: 9999\nreviews_a_day: 9999\nminutes_a_day: 1440\n",
		}, 4},
	} {
		for _, aside := range one.aside {
			s := openVault(t, vaulttest.Notes{
				"Term.md":     vaulttest.NewCardModel("Term", term),
				"On.md":       preset(one.goal + aside),
				"decks/On.md": deckOf("On", 40, 0),
			})

			got := byDeck(s.sessionAt(t, getToday(), getSaturday()))["decks/On.md"]
			if got != one.cards {
				t.Errorf("steered by its %s under %q the day was asked %d cards, want %d",
					one.what, aside, got, one.cards)
			}
		}
	}
}

// A preset limited by minutes keeps returning cards while minutes remain, and
// reviews that the preset does not count do not close it. Decks that reference no
// preset get their own day.
func TestAPresetSteeredByItsMinutesKeepsAskingOnNoReviews(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Steady.md": preset("goal: minutes_a_day\nminutes_a_day: 34\n" +
			"new_a_day: 12\nreviews_a_day: 0\n"),
		"decks/Steady.md": deckOf("Steady", 20, 0),
		"decks/Loose.md":  deckOf("", 20, 100),
	})

	// Six cards answered long enough ago to be due today, and none answered today.
	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	for i := range 6 {
		answer(t, before, cardID(i), 6*time.Second)
	}

	sat := s.sessionAt(t, getToday(), getSaturday())
	got := byDeck(sat)
	if got["decks/Steady.md"] != 20 {
		t.Errorf("the preset of no reviews was asked %d cards, want its 20",
			got["decks/Steady.md"])
	}
	if dueCount := countQueue(sat) - unseen(sat); dueCount != 6 {
		t.Errorf("the day was asked %d cards it dueCount, want 6", dueCount)
	}
	if got["decks/Loose.md"] != 20 {
		t.Errorf("the deck naming no preset was asked %d cards, want its 20",
			got["decks/Loose.md"])
	}
}

// A goal of a date paces the day: the material still to begin, over the days
// left to begin it in. Neither the minutes nor the counts cut it short.
func TestAGoalOfADatePacesTheDayOverTheDaysLeft(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		// Ten days from the Saturday to the day it aims at, counting both, and
		// a card is learned the day it is answered, so every one of them is a
		// day a card can be begun on.
		"By.md": preset("goal: by_date\nby_date: 2026-09-14\nlearned: retention\n" +
			"new_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 1\n"),
		"decks/By.md": deckOf("By", 40, 0),
	})

	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 4 {
		t.Errorf("forty cards over ten days was asked %d a day, want 4", got)
	}
}

// The due count is the count the session returns: the same numbers, deck by deck.
func TestWhatIsDueIsWhatTheSessionAsks(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Few.md":         preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Few.md":   deckOf("Few", 10, 0),
		"decks/Loose.md": deckOf("", 10, 100),
	})
	now := newFakeClock(getSaturday())

	sat := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	counts, err := s.newCountCardsDueAt(getToday(), now).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	// Two cards under the preset that keeps two, and the ten the defaults keep.
	if counts.New != 12 || counts.Due != 0 {
		t.Errorf("the vault has %d new and %d due, want 12 and 0", counts.New, counts.Due)
	}
	for _, one := range counts.Decks {
		if one.New+one.Due != sat[one.Deck] {
			t.Errorf("%s has %d due and is asked %d", one.Deck, one.New+one.Due, sat[one.Deck])
		}
	}
}

func countQueue(sat flashcards.SessionResult) int { return len(sat.Queue) }
