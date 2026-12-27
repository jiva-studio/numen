package flashcards_test

import (
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
)

// The decks naming no preset are one scope, so a second deck of them is a
// second deck of the same day and not a second day's work.
func TestDecksNamingNoPresetShareTheDefaultsBudget(t *testing.T) {
	t.Parallel()
	one := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"decks/One.md": deckOf("", 80, 0),
	})
	two := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"decks/One.md": deckOf("", 80, 0),
		"decks/Two.md": deckOf("", 80, 100),
	})

	target := int(time.Duration(review.NewDefaultPreset().MinutesADay) *
		time.Minute / review.GetDefaultCost().New)
	if got := countQueue(one.sessionAt(t, getToday(), getSaturday())); got != target {
		t.Fatalf("one deck on the defaults was asked %d cards, want %d", got, target)
	}
	if got := countQueue(two.sessionAt(t, getToday(), getSaturday())); got != target {
		t.Errorf("two decks on the defaults were asked %d cards, want %d", got, target)
	}
}

// The decks naming one preset are one scope, and the decks naming none are
// another beside it.
func TestDecksNamingOnePresetShareItsBudget(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":       vaulttest.NewCardModel("Term", term),
		"Six.md":        preset("new_a_day: 6\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/One.md":  deckOf("Six", 20, 0),
		"decks/Two.md":  deckOf("Six", 20, 100),
		"decks/Free.md": deckOf("", 20, 200),
	})

	got := byDeck(s.sessionAt(t, getToday(), getSaturday()))
	if got["decks/One.md"]+got["decks/Two.md"] != 6 {
		t.Errorf("the two decks of one preset were asked %d and %d, want six between them",
			got["decks/One.md"], got["decks/Two.md"])
	}
	if got["decks/Free.md"] != 20 {
		t.Errorf("the deck naming no preset was asked %d cards, want its 20",
			got["decks/Free.md"])
	}
}

// A session over the whole vault is the union of the presets it holds, so a
// minute under each of two is two minutes of cards.
func TestTwoPresetsOfAMinuteEachHoldTwoMinutesOfCards(t *testing.T) {
	t.Parallel()
	apart := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"First.md":     preset("goal: minutes_a_day\nnew_a_day: 50\nminutes_a_day: 1\n"),
		"Second.md":    preset("goal: minutes_a_day\nnew_a_day: 50\nminutes_a_day: 1\n"),
		"decks/One.md": deckOf("First", 20, 0),
		"decks/Two.md": deckOf("Second", 20, 100),
	})
	together := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"First.md":     preset("goal: minutes_a_day\nnew_a_day: 50\nminutes_a_day: 1\n"),
		"decks/One.md": deckOf("First", 20, 0),
		"decks/Two.md": deckOf("First", 20, 100),
	})

	target := int(time.Minute / review.GetDefaultCost().New)
	if got := countQueue(together.sessionAt(t, getToday(), getSaturday())); got != target {
		t.Fatalf("one minute over both decks was asked %d cards, want %d", got, target)
	}
	if got := countQueue(apart.sessionAt(t, getToday(), getSaturday())); got != 2*target {
		t.Errorf("a minute under each of two presets was asked %d cards, want %d", got, 2*target)
	}
}

// A day's new cards and a day's reviews are two budgets, so a preset out of the
// one goes on asking the other.
func TestSession_NewCardBudgetIndependentOfReviews(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"New.md":       preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/New.md": deckOf("New", 6, 0),
	})

	// Two cards answered long enough ago to be due today, for which the preset counts
	// no reviews.
	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	answer(t, before, cardID(0), 6*time.Second)
	answer(t, before, cardID(1), 6*time.Second)

	sat := s.sessionAt(t, getToday(), getSaturday())
	if got := unseen(sat); got != 2 {
		t.Errorf("the day was asked %d new cards, want the two it keeps", got)
	}
	if got := countQueue(sat) - unseen(sat); got != 0 {
		t.Errorf("a day keeping no reviews was asked %d of them", got)
	}
}

// the preset it now names.
func TestSession_RepointedDeckUsesNewPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"Few.md":      preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"Many.md":     preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("Few", 20, 0),
	})
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 2 {
		t.Fatalf("under the preset of two the day was asked %d new cards", got)
	}

	write(t, s, "decks/On.md", deckOf("Many", 20, 0))

	if got := unseen(s.sessionAt(t, getToday(), getSaturday().AddDate(0, 0, 1))); got != 5 {
		t.Errorf("under the preset of five the day was asked %d new cards, want 5", got)
	}
}

// What a day has already spent is spent against the preset the deck now names,
// so a deck repointed halfway through a day carries the morning with it.
func TestADeckRepointedInTheMiddleOfADayCarriesTheDaySpent(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"Few.md":      preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"Many.md":     preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("Few", 20, 0),
	})

	morning := s.run(t, getSaturday())
	for i := range 2 {
		answer(t, morning, cardID(i), 6*time.Second)
	}
	if got := unseen(s.sessionAt(t, getToday(), getSaturday().Add(time.Hour))); got != 0 {
		t.Fatalf("the preset of two was spent and the day was asked %d new cards", got)
	}

	write(t, s, "decks/On.md", deckOf("Many", 20, 0))

	if got := unseen(s.sessionAt(t, getToday(), getSaturday().Add(time.Hour))); got != 3 {
		t.Errorf("the day was asked %d new cards, want the five of the new preset less two", got)
	}
}

// A limit edited in the middle of a day applies from that moment, and what the
// day has already spent counts against it in both directions.
func TestALimitEditedInTheMiddleOfADayContainsAtOnce(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"On.md":       preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 20, 0),
	})

	morning := s.run(t, getSaturday())
	for i := range 3 {
		answer(t, morning, cardID(i), 6*time.Second)
	}
	evening := getSaturday().Add(time.Hour)
	if got := unseen(s.sessionAt(t, getToday(), evening)); got != 2 {
		t.Fatalf("five a day with three spent was asked %d new cards, want 2", got)
	}

	write(t, s, "On.md", preset("new_a_day: 8\nreviews_a_day: 0\nminutes_a_day: 0\n"))
	if got := unseen(s.sessionAt(t, getToday(), evening)); got != 5 {
		t.Errorf("raised to eight with three spent, the day was asked %d new cards, want 5", got)
	}

	write(t, s, "On.md", preset("new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\n"))
	if got := unseen(s.sessionAt(t, getToday(), evening)); got != 0 {
		t.Errorf("lowered to two with three spent, the day was asked %d new cards", got)
	}
}

// `counts` edited in the middle of a day is what the day is counted by: the
// showings the day already held are charged for from that moment.
func TestCountsEditedInTheMiddleOfADayCountsTheDayAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"On.md": preset("counts: cards\nnew_a_day: 0\nreviews_a_day: 3\n" +
			"minutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 2, 0),
	})

	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	answer(t, before, cardID(0), 6*time.Second)
	answer(t, before, cardID(1), 6*time.Second)

	// One card shown three times: one card and three showings.
	morning := s.run(t, getSaturday())
	for range 3 {
		answerAgain(t, morning, cardID(0), 4*time.Second)
	}

	evening := getSaturday().Add(2 * time.Hour)
	if got := countQueue(s.sessionAt(t, getToday(), evening)); got != 2 {
		t.Fatalf("counting in cards the evening was asked %d cards, want 2", got)
	}

	write(t, s, "On.md", preset("counts: shows\nnew_a_day: 0\nreviews_a_day: 3\n"+
		"minutes_a_day: 0\n"))
	if got := countQueue(s.sessionAt(t, getToday(), evening)); got != 0 {
		t.Errorf("counting in shows the evening was asked %d cards, want none", got)
	}
}

// A preset paused in the middle of a day stops the decks pointing at it, and
// the cards the day had already begun stop with them.
func TestAPresetPausedInTheMiddleOfADayStopsTheCardsItBegan(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"On.md":       preset("new_a_day: 5\nreviews_a_day: 5\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 20, 0),
	})

	// Two cards that were not recalled, which return later in the same day.
	morning := s.run(t, getSaturday())
	for i := range 2 {
		answerAgain(t, morning, cardID(i), 6*time.Second)
	}
	evening := getSaturday().Add(time.Hour)
	if got := countQueue(s.sessionAt(t, getToday(), evening)); got == 0 {
		t.Fatal("the running preset was asked nothing")
	}

	write(t, s, "On.md", preset("new_a_day: 0\nreviews_a_day: 0\nminutes_a_day: 0\n"))
	if got := countQueue(s.sessionAt(t, getToday(), evening)); got != 0 {
		t.Errorf("a paused preset was asked %d cards", got)
	}
}

// A day moved behind us in the middle of a day stops the preset from that
// moment.
func TestADayMovedPriorUsStopsThePresetAtOnce(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"On.md": preset("goal: by_date\nby_date: 2026-09-30\nlearned: retention\n" +
			"new_a_day: 4\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 20, 0),
	})
	// Twenty cards over the twenty-six days to the day it aims at.
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 1 {
		t.Fatalf("a preset aiming ahead was asked %d new cards, want 1", got)
	}

	write(t, s, "On.md", preset("goal: by_date\nby_date: 2026-09-01\nlearned: retention\n"+
		"new_a_day: 4\nreviews_a_day: 0\nminutes_a_day: 0\n"))
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 0 {
		t.Errorf("a preset past the day it aims at was asked %d new cards", got)
	}
}

// and is read only while the goal names it.
func TestAGoalMovedOffADayStartsThePresetAgain(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"On.md": preset("goal: by_date\nby_date: 2026-09-01\n" +
			"new_a_day: 4\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 20, 0),
	})
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 0 {
		t.Fatalf("a preset past the day it aims at was asked %d new cards", got)
	}

	write(t, s, "On.md", preset("goal: retention\nby_date: 2026-09-01\n"+
		"new_a_day: 4\nreviews_a_day: 0\nminutes_a_day: 0\n"))
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 4 {
		t.Errorf("a preset steered by its retention was asked %d new cards, want 4", got)
	}
}

// The budget is whole again when the day of review turns over, and not before:
// the small hours are the evening's day still.
func TestTheBudgetIsWholeAgainWhenTheDayTurnsOver(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"Five.md":     preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("Five", 30, 0),
	})

	// The Friday evening, spent to the last of the day's new cards.
	evening := time.Date(2026, 9, 4, 22, 0, 0, 0, time.Local)
	run := s.run(t, evening)
	for i := range 5 {
		answer(t, run, cardID(i), 6*time.Second)
	}

	for _, one := range []struct {
		targetTime time.Time
		newCount   int
	}{
		{evening.Add(time.Hour), 0},
		// Three in the morning is the Friday's review day still.
		{time.Date(2026, 9, 5, 3, 0, 0, 0, time.Local), 0},
		{time.Date(2026, 9, 5, 5, 0, 0, 0, time.Local), 5},
	} {
		if got := unseen(s.sessionAt(t, getToday(), one.targetTime)); got != one.newCount {
			t.Errorf("at %v the day was asked %d new cards, want %d", one.targetTime, got, one.newCount)
		}
	}
}

// A day with none of the load returns no cards, and the following day opens with
// the whole budget.
func TestSession_ZeroLoadDayYieldsNoCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"On.md":       preset("new_a_day: 8\nreviews_a_day: 0\nminutes_a_day: 0\nload: {sun: 0}\n"),
		"decks/On.md": deckOf("On", 40, 0),
	})

	for _, one := range []struct {
		targetTime time.Time
		cards      int
	}{
		{time.Date(2026, 9, 5, 10, 0, 0, 0, time.Local), 8},
		{time.Date(2026, 9, 6, 10, 0, 0, 0, time.Local), 0},
		{time.Date(2026, 9, 7, 10, 0, 0, 0, time.Local), 8},
	} {
		got := unseen(s.sessionAt(t, getToday(), one.targetTime))
		if got != one.cards {
			t.Errorf("%v was asked %d new cards, want %d", one.targetTime.Weekday(), got, one.cards)
		}
	}
}

// A review card is new on the day it was first answered at all, which is read off
// the times the answers carry and not the order the runs arrived in.
func TestADayIsCountedByTheTimesOfItsAnswersAndNotItsRuns(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":     vaulttest.NewCardModel("Term", term),
		"One.md":      preset("new_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/On.md": deckOf("One", 4, 0),
	})
	yesterday := getSaturday().AddDate(0, 0, -1)

	// Today's answer to the card, in a run named for yesterday, and yesterday's
	// in a run named for today: the files sort the other way about from the
	// answers in them.
	answer(t, s.runNamedReview(t, yesterday, getSaturday().Add(-2*time.Hour)), cardID(0), 6*time.Second)
	answer(t, s.runNamedReview(t, getSaturday(), yesterday), cardID(0), 6*time.Second)

	// The card was first answered yesterday, so today's answer to it is a
	// review and the day's one new card is still to be taken.
	if got := unseen(s.sessionAt(t, getToday(), getSaturday())); got != 1 {
		t.Errorf("the day was asked %d new cards, want the one it keeps", got)
	}
}

// A retention edited in the middle of a day applies to the cards from that
// moment. The cached cards from before the edit are discarded, so a session
// returns the cards at the target retention now in force.
func TestARetentionEditedInTheMiddleOfADayChangesWhatIsDue(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"On.md": preset("retention: 0.7\nnew_a_day: 0\nreviews_a_day: 50\n" +
			"minutes_a_day: 0\n"),
		"decks/On.md": deckOf("On", 3, 0),
	})

	// Three cards taken far enough to be learned, and left a week ago.
	for day := range 3 {
		run := s.run(t, getSaturday().AddDate(0, 0, day-6))
		for i := range 3 {
			answer(t, run, cardID(i), 6*time.Second)
		}
	}
	// The working out under the old target, remembered where the next one will
	// look for it.
	was, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if got := countQueue(s.sessionAt(t, getToday(), getSaturday())); got != 0 {
		t.Fatalf("asking for 0.7 of the cards back, %d were dueCount today", got)
	}

	write(t, s, "On.md", preset("retention: 0.99\nnew_a_day: 0\nreviews_a_day: 50\n"+
		"minutes_a_day: 0\n"))

	now, err := s.schedules.Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	on := review.CardID{Card: cardID(0), Template: "Say it"}
	if now[on].Due.Equal(was[on].Due) {
		t.Errorf("the target moved and the card still comes round at %v", now[on].Due)
	}
	if got := countQueue(s.sessionAt(t, getToday(), getSaturday())); got != 3 {
		t.Errorf("asking for 0.99 of the cards back, %d were dueCount today, want 3", got)
	}
}
