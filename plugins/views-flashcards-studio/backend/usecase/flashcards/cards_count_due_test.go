package flashcards_test

import (
	"context"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/presets"
)

// What a day came to is counted under the preset each deck names, over as many
// sessions as the day held. A deck naming no preset comes under the defaults.
func TestWhatADayCameToBelowEachPresetOfAVault(t *testing.T) {
	t.Parallel()
	s := openVault(t, getScheduledVault())

	// Two sessions of the one day, each writing a file of its own.
	morning := s.run(t, getSaturday())
	answer(t, morning, "k7m2xq9fzp", 6*time.Second)
	evening := s.run(t, getSaturday().Add(9*time.Hour))
	answer(t, evening, "zpqrstvwxy", 9*time.Second)
	answer(t, evening, "3f4g5h6j7k", 4*time.Second)

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday().Add(10*time.Hour))).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	want := []review.PresetCardsDue{
		{
			Preset: "", Decks: 1, Cards: 1, Due: 1,
			Answered: 1, ReviewedNew: 1, Took: 4 * time.Second,
			Budget: review.Budget{New: 10, Reviews: 200, Minutes: 20},
			Limits: review.Limits{
				Minutes: review.ClosedMinutes, Backlog: review.ClosedBacklog,
			},
		},
		{
			Preset: "Sanskrit.md", Decks: 2, Cards: 2, Due: 2,
			Answered: 2, ReviewedNew: 2, Took: 15 * time.Second,
			Budget: review.Budget{New: 4, Reviews: 23, Minutes: 10},
			Limits: review.Limits{
				Minutes: review.ClosedMinutes, Backlog: review.ClosedBacklog,
			},
		},
	}
	if len(counts.Presets) != len(want) {
		t.Fatalf("the day came to %+v, want %+v", counts.Presets, want)
	}
	for item, one := range want {
		if counts.Presets[item] != one {
			t.Errorf("%q came to %+v, want %+v", one.Preset, counts.Presets[item], one)
		}
	}
}

// A vault holding no preset at all is one scope: the defaults, with every deck
// under them.
func TestAVaultContainingNoPresetExistsOnTheDefaults(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":      vaulttest.NewCardModel("Term", term),
		"decks/One.md": deckOf("", 20, 0),
		"decks/Two.md": deckOf("", 20, 100),
	})

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday())).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	want := review.PresetCardsDue{
		Preset: "", Decks: 2, Cards: 40, New: 40,
		Budget: review.NewDefaultPreset().GetAllowance(getToday(), getSaturday(), review.Spent{}, 0, 0).Keeps,
		Limits: review.NewDefaultPreset().GetAllowance(getToday(), getSaturday(), review.Spent{}, 0, 0).Limits,
	}
	if len(counts.Presets) != 1 {
		t.Fatalf("the vault came to %+v, want the defaults alone", counts.Presets)
	}
	if counts.Presets[0] != want {
		t.Errorf("the defaults came to %+v, want %+v", counts.Presets[0], want)
	}
}

// A preset that no deck points at is still listed in the count, with no day
// counts.
func TestAPresetNoDeckPointsAtExistsInTheCount(t *testing.T) {
	t.Parallel()
	files := make(vaulttest.Notes, len(getScheduledVault())+1)
	maps.Copy(files, getScheduledVault())
	files["Empty.md"] = vaulttest.NewPreset("Empty", "---\ntype: preset\ngoal: minutes_a_day\nminutes_a_day: 137\n---\n\n# Empty\n")
	s := openVault(t, files)

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday())).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	var target *review.PresetCardsDue
	for item, one := range counts.Presets {
		if one.Preset == "Empty.md" {
			target = &counts.Presets[item]
		}
	}
	if target == nil {
		t.Fatalf("the preset nothing points at is not in the count: %+v", counts.Presets)
	}
	if *target != (review.PresetCardsDue{Preset: "Empty.md"}) {
		t.Errorf("it came to %+v, want a preset nothing is under", *target)
	}
}

// What was answered on another day is not what today came to, and neither is an
// answer taken back.
func TestCountCardsDue_CountsOnlyAnswersOfThatDay(t *testing.T) {
	t.Parallel()
	s := openVault(t, getScheduledVault())

	before := s.run(t, getSaturday().AddDate(0, 0, -1))
	answer(t, before, "k7m2xq9fzp", 6*time.Second)

	session := s.run(t, getSaturday())
	provided := answer(t, session, "zpqrstvwxy", 9*time.Second)
	if _, err := session.TakeBack(t.Context(), provided); err != nil {
		t.Fatal(err)
	}

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday().Add(time.Hour))).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range counts.Presets {
		if one.Answered != 0 || one.Took != 0 {
			t.Errorf("%q came to %+v, want a day nothing is on", one.Preset, one)
		}
	}
}

// Answers are counted per deck as well as per preset, so a deck without answers
// today does not accept the count of another deck on the same preset.
func TestCountCardsDue_CountsAnswersPerDeck(t *testing.T) {
	t.Parallel()
	s := openVault(t, getScheduledVault())

	// One card of one of the two decks the Sanskrit preset schedules.
	answer(t, s.run(t, getSaturday()), "k7m2xq9fzp", 6*time.Second)

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday().Add(time.Hour))).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]int{"decks/Roots.md": 1, "decks/Mantras.md": 0, "decks/Terms.md": 0}
	for _, one := range counts.Decks {
		if one.Answered != want[one.Deck] {
			t.Errorf("%s was answered %d today, want %d", one.Deck, one.Answered, want[one.Deck])
		}
	}
	for _, one := range counts.Presets {
		if one.Preset == "Sanskrit.md" && one.Answered != 1 {
			t.Errorf("the preset of the two decks was answered %d today, want 1", one.Answered)
		}
	}
}

// The count is requested for every vault, and again when the window opens, a
// session ends or a vault changes. A repeated count over unchanged answers
// replays nothing.
func TestASecondCountReadsTheSchedulesOutOfTheCache(t *testing.T) {
	t.Parallel()
	s := openVault(t, getScheduledVault())
	answer(t, s.run(t, getSaturday()), "k7m2xq9fzp", 6*time.Second)

	replayed := 0
	s.schedules.GetScheduler = func(retention float64) review.Scheduler {
		return replaying{Scheduler: review.NewFSRSAt(retention), answers: &replayed}
	}
	counter := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday().Add(time.Hour)))

	if _, err := counter.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	first := replayed
	if first == 0 {
		t.Fatal("the first count replayed nothing, and there is no cache to have filled")
	}
	if _, err := counter.Execute(t.Context(), s.vault); err != nil {
		t.Fatal(err)
	}
	if replayed != first {
		t.Errorf("the second count replayed %d answers, want none", replayed-first)
	}
}

// replaying is a scheduler saying how many answers were worked out through it.
type replaying struct {
	review.Scheduler
	answers *int
}

func (r replaying) Next(
	s review.Schedule, pos time.Time, rating review.Rating,
) review.Schedule {
	*r.answers++
	return r.Scheduler.Next(s, pos, rating)
}

func answer(t *testing.T, record timedRun, card string, took time.Duration) string {
	t.Helper()
	return answerWith(t, record, card, review.Good, took)
}

func answerAgain(t *testing.T, record timedRun, card string, took time.Duration) string {
	t.Helper()
	return answerWith(t, record, card, review.Again, took)
}

func answerWith(
	t *testing.T, record timedRun, card string,
	rating review.Rating, took time.Duration,
) string {
	t.Helper()
	provided, err := record.Answer(
		t.Context(), review.CardID{Card: card, Template: "Say it"}, rating, took)
	if err != nil {
		t.Fatal(err)
	}
	return provided.ID
}

// A preset a deck names is pointed at whatever the deck holds, and how many
// cards stand under it is counted beside that.
func TestAnEmptyDeckStillPointsAtItsPreset(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Empty.md":       preset("new_a_day: 4\nreviews_a_day: 20\n"),
		"Unnamed.md":     preset("new_a_day: 4\nreviews_a_day: 20\n"),
		"decks/Empty.md": deckOf("Empty", 0, 0),
		"decks/Full.md":  deckOf("Empty", 3, 0),
	})

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday())).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	got := make(map[string][2]int, len(counts.Presets))
	for _, one := range counts.Presets {
		got[one.Preset] = [2]int{one.Decks, one.Cards}
	}
	want := map[string][2]int{"Empty.md": {2, 3}, "Unnamed.md": {0, 0}}
	for path, one := range want {
		if got[path] != one {
			t.Errorf("%s is named by %d decks holding %d cards, want %d and %d",
				path, got[path][0], got[path][1], one[0], one[1])
		}
	}
}

// A preset nothing but an empty deck names is still named by that deck.
func TestAPresetOnlyAnEmptyDeckNamesIsPointedAt(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Empty.md":       preset("new_a_day: 4\nreviews_a_day: 20\n"),
		"decks/Empty.md": deckOf("Empty", 0, 0),
	})

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday())).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range counts.Presets {
		if one.Preset != "Empty.md" {
			continue
		}
		if one.Decks != 1 || one.Cards != 0 {
			t.Errorf("the preset is named by %d decks holding %d cards, want 1 and 0",
				one.Decks, one.Cards)
		}
		return
	}
	t.Error("the preset was not among what the vault holds")
}

// A count is dropped once the window that requested it is gone. Counting a
// vault reads every deck in it and replays its whole answer log.
//
// The scenario has no reader for the vault, so nothing past the first check can
// run.
func TestACountIsDroppedOnceTheWindowHasMissing(t *testing.T) {
	t.Parallel()
	removed, went := context.WithCancel(t.Context())
	went()

	u := flashcards.NewCountCardsDue(
		flashcards.ListReviewCards{}, nil, flashcards.Schedules{}, presets.OpenReads{},
		review.Day{In: time.Local}, vaulttest.NewClock(),
	)
	_, err := u.Execute(removed, domain.Vault{ID: "01ARZ3NDEKTSV4RRFFQ69G5FAV"})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("the count came back with %v", err)
	}
}

func getLearnedHour() time.Time {
	return time.Date(2026, 9, 2, 10, 0, 0, 0, time.Local)
}

func getLearnedVault() vaulttest.Notes {
	return vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Recall.md":      preset("learned: retention\nretention: 0.9\n"),
		"decks/One.md":   deckOf("Recall", 3, 0),
		"decks/Two.md":   deckOf("Recall", 2, 10),
		"decks/Three.md": deckOf("", 2, 20),
	}
}

// The number of learned cards in a deck is counted by the rule of the preset
// the deck names, and two decks on one preset are counted by the same rule.
func TestADecksLearnedCardsAreCountedByItsOwnPresetsRule(t *testing.T) {
	t.Parallel()
	s := openVault(t, getLearnedVault())

	run := s.run(t, getLearnedHour())
	answer(t, run, "card000000", 5*time.Second)
	answer(t, run, "card000010", 5*time.Second)
	answer(t, run, "card000020", 5*time.Second)

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getLearnedHour().Add(time.Minute))).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]review.DeckCardsDue{
		// The rule is a chance of recall, and a card answered a minute ago is
		// as likely to be recalled as a card gets.
		"decks/One.md": {Deck: "decks/One.md", ReviewCards: 3, Learned: 1},
		"decks/Two.md": {Deck: "decks/Two.md", ReviewCards: 2, Learned: 1},
		// The defaults count by an interval of three weeks, which a card
		// answered once is nowhere near.
		"decks/Three.md": {Deck: "decks/Three.md", ReviewCards: 2, Learned: 0},
	}
	for _, one := range counts.Decks {
		if one.Learned != want[one.Deck].Learned || one.ReviewCards != want[one.Deck].ReviewCards {
			t.Errorf("%s has %d learned of %d, want %d of %d",
				one.Deck, one.Learned, one.ReviewCards,
				want[one.Deck].Learned, want[one.Deck].ReviewCards)
		}
	}
	if len(counts.Decks) != len(want) {
		t.Errorf("the vault came to %d decks, want %d", len(counts.Decks), len(want))
	}
}

func TestCountCardsDue_UnansweredDeckHasZeroLearned(t *testing.T) {
	t.Parallel()
	s := openVault(t, getLearnedVault())

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getLearnedHour())).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	for _, one := range counts.Decks {
		if one.Learned != 0 {
			t.Errorf("%s has %d learned before review",
				one.Deck, one.Learned)
		}
	}
}

// A deck holding no cards is counted for nothing: it has no review card to stand
// learned.
func TestADeckOfNoCardsIsCountedForNothing(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Recall.md":      preset("learned: retention\nretention: 0.9\n"),
		"decks/Empty.md": deckOf("Recall", 0, 0),
		"decks/One.md":   deckOf("Recall", 1, 0),
	})

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getLearnedHour())).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	for _, one := range counts.Decks {
		if one.Deck == "decks/Empty.md" {
			t.Errorf("a deck of no cards came to %+v", one)
		}
	}
}

// The number of unbegun review cards in a deck is counted in the same pass, so
// a deck whose review cards are all unbegun reports that on its own row.
func TestADecksUnbegunCardsAreCounted(t *testing.T) {
	t.Parallel()
	s := openVault(t, getLearnedVault())

	before, err := s.newCountCardsDueAt(getToday(), newFakeClock(getLearnedHour())).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	for _, one := range before.Decks {
		if one.Unbegun != one.ReviewCards {
			t.Errorf("%s has %d unbegun of %d, want all",
				one.Deck, one.Unbegun, one.ReviewCards)
		}
	}

	run := s.run(t, getLearnedHour())
	answer(t, run, "card000000", 5*time.Second)

	after, err := s.newCountCardsDueAt(getToday(), newFakeClock(getLearnedHour().Add(time.Minute))).
		Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"decks/One.md": 2, "decks/Two.md": 2, "decks/Three.md": 2}
	for _, one := range after.Decks {
		if one.Unbegun != want[one.Deck] {
			t.Errorf("%s has %d unbegun, want %d", one.Deck, one.Unbegun, want[one.Deck])
		}
	}
}

func TestTheCountOfAVaultIsTheSumOfItsDecksAndOfItsPresets(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		// The goal of minutes does not use the two counts, and the goal of retention uses nothing else.
		"Timed.md":       preset("goal: minutes_a_day\nminutes_a_day: 4\nnew_a_day: 1\nreviews_a_day: 1\n"),
		"Counted.md":     preset("goal: retention\nnew_a_day: 3\nreviews_a_day: 2\n"),
		"decks/Verbs.md": deckOf("Timed", 20, 0),
		"decks/Nouns.md": deckOf("Timed", 10, 100),
		"decks/Roots.md": deckOf("Counted", 20, 200),
		"decks/Loose.md": deckOf("", 10, 300),
	})
	before := s.run(t, getSaturday().AddDate(0, 0, -30))
	for _, from := range []int{0, 100, 200, 300} {
		for i := range 4 {
			answer(t, before, cardID(from+i), 6*time.Second)
		}
	}

	counts, err := s.newCountCardsDueAt(getToday(), newFakeClock(getSaturday())).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}

	type sum struct{ cards, due, unbegun int }
	whole := sum{cards: counts.ReviewCards, due: counts.Due, unbegun: counts.New}
	var inDecks, inPresets sum
	for _, one := range counts.Decks {
		inDecks = sum{cards: inDecks.cards + one.ReviewCards, due: inDecks.due + one.Due, unbegun: inDecks.unbegun + one.New}
	}
	rows := make(map[string]sum)
	for _, one := range counts.Presets {
		inPresets = sum{cards: inPresets.cards + one.Cards, due: inPresets.due + one.Due, unbegun: inPresets.unbegun + one.New}
		rows[one.Preset] = sum{cards: one.Cards, due: one.Due, unbegun: one.New}

		asked := s.openSessionByPreset(t, getToday(), getSaturday(), one.Preset)
		if newCards := unseen(asked); newCards != one.New || countQueue(asked)-newCards != one.Due {
			t.Errorf("the session over %q has %d due and %d new cards, want %d and %d",
				one.Preset, countQueue(asked)-newCards, newCards, one.Due, one.New)
		}
	}
	if whole.cards != 60 || inDecks != whole || inPresets != whole {
		t.Errorf("the vault has %+v, its decks %+v and its presets %+v, want 60 cards and three equal sums", whole, inDecks, inPresets)
	}
	if got := rows["Timed.md"]; got.due <= 1 || got.unbegun <= 1 {
		t.Errorf("the preset with a goal of minutes has %+v, want more than its two counts", got)
	}
	if got, want := rows["Counted.md"], (sum{cards: 20, due: 2, unbegun: 3}); got != want {
		t.Errorf("the preset with a goal of retention has %+v, want %+v", got, want)
	}
}
