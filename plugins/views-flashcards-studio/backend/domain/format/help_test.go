package format_test

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

func TestTheExamplesOfTheHelpOfDecks(t *testing.T) {
	raw, err := os.ReadFile("../../../help/decks.md")
	if err != nil {
		t.Fatalf("read help: %v", err)
	}
	parts := strings.Split(string(raw), "```markdown\n")[1:]
	if len(parts) < 2 {
		t.Fatalf("examples = %d, want a card model and a deck", len(parts))
	}
	modelText, _, _ := strings.Cut(parts[0], "```")
	deckText, _, _ := strings.Cut(parts[1], "```")

	model := format.ReadCardModel(note(t, modelText))
	if len(model.Problems) != 0 || len(model.Templates) != 1 || !slices.Equal(model.Fields, []string{"Name", "Height"}) {
		t.Errorf("card model = %+v", model)
	}

	deck := format.ReadDeck(note(t, deckText))
	if len(deck.Problems) != 0 || len(deck.Sections) != 1 || len(deck.Cards) != 1 {
		t.Fatalf("deck = %+v", deck)
	}
	if card := deck.Cards[0]; card.CardModelLink != "Animal" || len(card.Values) != 2 {
		t.Errorf("card = %+v", card)
	}
}

func TestACardWithoutALoneWikilinkHasNoCardModel(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n## Llama\n\nSee [[Animal]].\n\n### Name\n\nLlama\n"))
	getProblem(t, deck.Problems, format.FaultNoCardModel)
}
