package flashcards_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

// The debt is paid oldest first, whatever order the cards stand in their deck.
//
// A day that cannot pay all of it answers the review cards waiting longest and
// leaves the rest of the pile standing.
func TestTheDebtIsPaidOldestFirst(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":       vaulttest.NewCardModel("Term", term),
		"Two.md":        preset("new_a_day: 0\nreviews_a_day: 2\nminutes_a_day: 0\n"),
		"decks/Five.md": deckOf("Two", 5, 0),
	})
	// The cards stand in their deck in the reverse of the order they came round
	// in: the last of them was answered longest ago.
	for i := range 5 {
		answer(t, s.run(t, getSaturday().AddDate(0, 0, -10+i)), cardID(4-i), 6*time.Second)
	}

	got := reviewCards(s.openSessionByPreset(t, getToday(), getSaturday(), "Two.md"))
	want := []review.CardID{getReviewCard(4), getReviewCard(3)}
	if !slices.Equal(got, want) {
		t.Errorf("a day of two reviews asked %v, want %v", got, want)
	}
	for _, one := range []int{2, 1, 0} {
		if slices.Contains(got, getReviewCard(one)) {
			t.Errorf("%s was asked, and the day had room for the two older", cardID(one))
		}
	}
}

// A session over several presets is deterministic: the same request over the same
// vault returns the same cards in the same order, review card by review card.
func TestASessionOverSeveralPresetsIsTheSameSessionTwice(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":    vaulttest.NewCardModel("Term", term),
		"One.md":     preset("new_a_day: 2\nreviews_a_day: 2\nminutes_a_day: 0\n"),
		"Two.md":     preset("new_a_day: 3\nreviews_a_day: 2\nminutes_a_day: 0\n"),
		"Three.md":   preset("new_a_day: 1\nreviews_a_day: 2\nminutes_a_day: 0\n"),
		"decks/A.md": deckOf("One", 6, 0),
		"decks/B.md": deckOf("Two", 6, 100),
		"decks/C.md": deckOf("Three", 6, 200),
		"decks/D.md": deckOf("One", 6, 300),
	})
	// A debt under each preset, so every one of them has both sides of its day
	// to spend and none of them is handed its cards in one lump.
	for _, days := range []int{-9, -8} {
		record := s.run(t, getSaturday().AddDate(0, 0, days))
		for _, from := range []int{0, 100, 200, 300} {
			for i := range 2 {
				answer(t, record, cardID(from+i), 6*time.Second)
			}
		}
	}

	first := reviewCards(s.sessionAt(t, getToday(), getSaturday()))
	if len(first) == 0 {
		t.Fatal("the session asked nothing")
	}
	for range 5 {
		if again := reviewCards(s.sessionAt(t, getToday(), getSaturday())); !slices.Equal(first, again) {
			t.Fatalf("the session asked %v, and the same request asked %v", first, again)
		}
	}
}

func (s vaulted) openSession(
	t *testing.T, day review.Day, now time.Time, pos flashcards.Scope,
) (flashcards.SessionResult, error) {
	t.Helper()
	return flashcards.NewSession(
		s.assigning, s.standings, s.schedules,
		s.presets, day, newFakeClock(now),
	).Execute(t.Context(), s.vault, pos)
}

func (s vaulted) openSessionByPreset(
	t *testing.T, day review.Day, now time.Time, preset string,
) flashcards.SessionResult {
	t.Helper()
	sat, err := s.openSession(t, day, now, flashcards.Scope{Preset: preset, IsNamed: true})
	if err != nil {
		t.Fatal(err)
	}
	return sat
}

// Starting a session on a preset applies it to the cards of every deck that
// references it, and to no card of another preset.
func TestASessionOverAPresetAsksTheDecksThatPointAtIt(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":         vaulttest.NewCardModel("Term", term),
		"Steady.md":       preset("new_a_day: 20\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"Other.md":        preset("new_a_day: 20\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Birds.md":  deckOf("Steady", 3, 0),
		"decks/Trees.md":  deckOf("Steady", 4, 100),
		"decks/Rivers.md": deckOf("Other", 5, 200),
	})

	got := byDeck(s.openSessionByPreset(t, getToday(), getSaturday(), "Steady.md"))
	want := map[string]int{"decks/Birds.md": 3, "decks/Trees.md": 4}
	for deck, cards := range want {
		if got[deck] != cards {
			t.Errorf("%s was asked %d cards, want %d", deck, got[deck], cards)
		}
	}
	if len(got) != len(want) {
		t.Errorf("the session held %v, want %v", got, want)
	}
}

// The decks naming no preset are a preset of their own, and the session over it
// is opened by naming no note.
func TestASessionOverThePresetOfTheDecksNamingNone(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Steady.md":      preset("new_a_day: 20\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Loose.md": deckOf("", 3, 0),
		"decks/Birds.md": deckOf("Steady", 4, 100),
	})

	got := byDeck(s.openSessionByPreset(t, getToday(), getSaturday(), ""))
	if len(got) != 1 || got["decks/Loose.md"] != 3 {
		t.Errorf("the session held %v, want three cards of decks/Loose.md", got)
	}
}

// The cards a preset offers are what its own allowance admits for the day, and
// the decks under it share that one budget.
func TestSession_PresetBudgetLimitsSessionCards(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Five.md":        preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Birds.md": deckOf("Five", 10, 0),
		"decks/Trees.md": deckOf("Five", 10, 100),
	})

	if got := countQueue(s.openSessionByPreset(t, getToday(), getSaturday(), "Five.md")); got != 5 {
		t.Errorf("a preset of five new cards a day offered %d", got)
	}
}

// A second session over the same preset takes up where the first left off: what
// the day has spent is off the allowance the tile was drawn from.
func TestASecondSessionOverAPresetConsumesUpWhereTheFirstLeftOff(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":       vaulttest.NewCardModel("Term", term),
		"Five.md":       preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Five.md": deckOf("Five", 20, 0),
	})
	if got := unseen(s.openSessionByPreset(t, getToday(), getSaturday(), "Five.md")); got != 5 {
		t.Fatalf("the morning was asked %d new cards, want 5", got)
	}

	morning := s.run(t, getSaturday())
	for i := range 3 {
		answer(t, morning, cardID(i), 6*time.Second)
	}

	if got := unseen(s.openSessionByPreset(t, getToday(), getSaturday().Add(2*time.Hour), "Five.md")); got != 2 {
		t.Errorf("the evening was asked %d new cards, want 2", got)
	}
}

// A deck and a preset are two answers to which cards were meant, and the
// session puts the question back.
func TestNamingADeckAndAPresetTogetherIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Steady.md":      preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Birds.md": deckOf("Steady", 3, 0),
	})

	_, err := s.openSession(t, getToday(), getSaturday(), flashcards.Scope{
		Deck: "decks/Birds.md", Preset: "Steady.md", IsNamed: true,
	})
	if !errors.Is(err, flashcards.ErrBothNamed) {
		t.Fatalf("a deck and a preset together were answered with %v", err)
	}
}

// A preset that no deck references applies to no cards, and the session reports
// that.
func TestASessionOverAPresetNothingPointsAtIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":        vaulttest.NewCardModel("Term", term),
		"Steady.md":      preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"Lonely.md":      preset("new_a_day: 5\nreviews_a_day: 0\nminutes_a_day: 0\n"),
		"decks/Birds.md": deckOf("Steady", 3, 0),
	})

	_, err := s.openSession(t, getToday(), getSaturday(), flashcards.Scope{Preset: "Lonely.md", IsNamed: true})
	if !errors.Is(err, flashcards.ErrSchedulesNothing) {
		t.Fatalf("a preset nothing points at was answered with %v", err)
	}
	if !strings.Contains(err.Error(), "no deck") {
		t.Errorf("the reason shown is %q", err)
	}
}

func TestASessionOverAPausedPresetIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md":         vaulttest.NewCardModel("Term", term),
		"Paused.md":       preset("new_a_day: 0\nreviews_a_day: 0\n"),
		"decks/Paused.md": deckOf("Paused", 6, 0),
	})

	_, err := s.openSession(t, getToday(), getSaturday(), flashcards.Scope{Preset: "Paused.md", IsNamed: true})
	if !errors.Is(err, flashcards.ErrSchedulesNothing) {
		t.Fatalf("a paused preset was answered with %v", err)
	}
	if !strings.Contains(err.Error(), "paused") {
		t.Errorf("the reason shown is %q", err)
	}
}

// A session over a preset whose day is spent returns `ErrSchedulesNothing`: the
// first session uses the whole allowance, and the second reports that nothing is
// left.
func TestASessionOverAPresetWhoseDayIsSpentIsRefused(t *testing.T) {
	t.Parallel()
	s := openVault(t, vaulttest.Notes{
		"Term.md": vaulttest.NewCardModel("Term", term),
		"Two.md": preset(
			"new_a_day: 2\nreviews_a_day: 0\nminutes_a_day: 0\ncounts: shows\n"),
		"decks/Two.md":  deckOf("Two", 6, 0),
		"decks/Rest.md": deckOf("", 6, 100),
	})
	if got := unseen(s.openSessionByPreset(t, getToday(), getSaturday(), "Two.md")); got != 2 {
		t.Fatalf("the morning was asked %d new cards, want 2", got)
	}

	morning := s.run(t, getSaturday())
	for i := range 2 {
		answer(t, morning, cardID(i), 6*time.Second)
	}

	_, err := s.openSession(t, getToday(), getSaturday().Add(2*time.Hour), flashcards.Scope{Preset: "Two.md", IsNamed: true})
	if !errors.Is(err, flashcards.ErrSchedulesNothing) {
		t.Fatalf("a spent day was answered with %v", err)
	}
	if !strings.Contains(err.Error(), "spent") {
		t.Errorf("the reason shown is %q", err)
	}
}
