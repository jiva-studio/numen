package flashcards_test

import (
	"context"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/review"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/internal/vaulttest"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/cards"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/usecase/flashcards"
)

const (
	shoppingDeck = "decks/Shopping.md"
	shoppingCopy = "decks/Shopping (conflict 2026-12-27).md"
)

// newCopiedNotes returns a deck of the cards 0 to 3 and its conflict copy of the cards 2 to 5, each scheduled by a
// preset of its own.
func newCopiedNotes() map[string]string {
	notes := newPointedNotes()
	return map[string]string{
		"Term.md":     notes["Term.md"],
		"Sanskrit.md": notes["Sanskrit.md"],
		"Grammar.md":  notes["Grammar.md"],
		shoppingDeck:  newPointingDeck(createPresetLink("Sanskrit"), 0, 4),
		shoppingCopy:  newPointingDeck(createPresetLink("Grammar"), 2, 4),
	}
}

func getCopiedCards(deck, conflictCopy string) []string {
	return []string{
		conflictCopy + "|" + cardID(4) + "|Say it",
		conflictCopy + "|" + cardID(5) + "|Say it",
		deck + "|" + cardID(0) + "|Say it",
		deck + "|" + cardID(1) + "|Say it",
		deck + "|" + cardID(2) + "|Say it",
		deck + "|" + cardID(3) + "|Say it",
	}
}

func listSortedCards(t *testing.T, s vaulted, reviewCards flashcards.ListReviewCards) []string {
	t.Helper()
	out := listCards(t, s, reviewCards)
	slices.Sort(out)
	return out
}

type reversedNotes struct{ vaulttest.Queries }

func (n reversedNotes) ListPathsOfType(ctx context.Context, id domain.VaultID, noteType domain.NoteType) ([]string, error) {
	paths, err := n.Queries.ListPathsOfType(ctx, id, noteType)
	paths = slices.Clone(paths)
	slices.Reverse(paths)
	return paths, err
}

func TestACardOfADeckAndOfItsConflictCopyIsListedOnceFromTheDeck(t *testing.T) {
	t.Parallel()
	for _, one := range []struct{ name, deck, conflictCopy string }{
		{"in one folder", shoppingDeck, shoppingCopy},
		{"with the deck in another folder", "food/week/Shopping.md", shoppingCopy},
		{"with the deck renamed", "decks/Things to buy at the market on the way home.md", shoppingCopy},
	} {
		t.Run(one.name, func(t *testing.T) {
			t.Parallel()
			notes := newCopiedNotes()
			deck := notes[shoppingDeck]
			delete(notes, shoppingDeck)
			notes[one.deck] = deck
			s := openVault(t, notes)
			want := getCopiedCards(one.deck, one.conflictCopy)
			slices.Sort(want)

			if got := listSortedCards(t, s, s.standings); !slices.Equal(got, want) {
				t.Errorf("listed %v, want %v", got, want)
			}
			reversed := flashcards.NewListReviewCards(
				s.env.Ports.Readers, reversedNotes{s.notes}, cards.NewRead(s.env.Ports.Readers, s.links))
			if got := listSortedCards(t, s, reversed); !slices.Equal(got, want) {
				t.Errorf("listed %v with the decks in reverse order, want %v", got, want)
			}
		})
	}
}

func TestTheCardsOfAConflictCopyAreListedWhileItsDeckIsGone(t *testing.T) {
	t.Parallel()
	s := openVault(t, newCopiedNotes())
	whole := listSortedCards(t, s, s.standings)

	remove(t, s, shoppingDeck)
	want := []string{
		shoppingCopy + "|" + cardID(2) + "|Say it",
		shoppingCopy + "|" + cardID(3) + "|Say it",
		shoppingCopy + "|" + cardID(4) + "|Say it",
		shoppingCopy + "|" + cardID(5) + "|Say it",
	}
	if got := listSortedCards(t, s, s.standings); !slices.Equal(got, want) {
		t.Errorf("listed %v without the deck, want %v", got, want)
	}

	write(t, s, shoppingDeck, newCopiedNotes()[shoppingDeck])
	if got := listSortedCards(t, s, s.standings); !slices.Equal(got, whole) {
		t.Errorf("listed %v after the deck came back, want %v", got, whole)
	}
}

func TestTheSessionTheCountsAndTheCurvesAgreeOnTheCardsOfACopiedDeck(t *testing.T) {
	t.Parallel()
	s := openVault(t, newCopiedNotes())

	session, err := s.session(getToday()).Execute(t.Context(), s.vault, flashcards.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if got := len(session.Queue); got != 6 {
		t.Errorf("the session asks %d cards, want 6", got)
	}

	counts, err := s.newCountCardsDue(getToday()).Execute(t.Context(), s.vault)
	if err != nil {
		t.Fatal(err)
	}
	if counts.ReviewCards != 6 || counts.New != 6 {
		t.Errorf("counted %d cards and %d new, want 6 and 6", counts.ReviewCards, counts.New)
	}
	perDeck := make(map[string]int)
	for _, one := range counts.Decks {
		perDeck[one.Deck] = one.ReviewCards
	}
	if perDeck[shoppingDeck] != 4 || perDeck[shoppingCopy] != 2 {
		t.Errorf("counted %v, want 4 cards of the deck and 2 of its copy", perDeck)
	}

	perPreset := make(map[string]int)
	for _, one := range counts.Presets {
		perPreset[one.Preset] = one.Cards
	}
	for path, want := range map[string]int{"Sanskrit.md": 4, "Grammar.md": 2} {
		if perPreset[path] != want {
			t.Errorf("counted %d cards of %s, want %d", perPreset[path], path, want)
		}
		curve, err := s.curves(getNoon()).Execute(t.Context(), s.vault, path,
			review.Preset{Goal: review.GoalMinutes, MinutesADay: 20, NewADay: 8, ReviewsADay: 45})
		if err != nil {
			t.Fatal(err)
		}
		if curve.Cards != want || curve.Unbegun != want {
			t.Errorf("the curve of %s has %d cards and %d new, want %d", path, curve.Cards, curve.Unbegun, want)
		}
	}
}
