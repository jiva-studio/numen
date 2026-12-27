package plugins

import (
	"encoding/json"
	"strings"
	"testing"
)

const (
	flashcardsPlugin  = "views-flashcards-studio"
	flashcardsService = "md.numen.views.flashcards.studio/"
	termModel         = "---\ntype: card-model\nfields:\n  - Word\n  - Meaning\n---\n\n## Say it\n\n### Front\n\n{{Word}}\n\n" +
		"### Back\n\n{{Meaning}}\n"
	seedCard = "\n## Seed ^k7m2xq9fzp\n\n[[Term]]\n\n### Word\n\nSeed\n\n### Meaning\n\nA plant before it grows\n"
	rootCard = "\n## Root ^zpqrstvwxy\n\n[[Term]]\n\n### Word\n\nRoot\n\n### Meaning\n\nWhat holds a plant in the soil\n"
)

type reviewSession struct {
	Run   string `json:"run"`
	Cards []struct {
		CardID   string `json:"cardId"`
		Template string `json:"template"`
		Front    string `json:"front"`
		Back     string `json:"back"`
	} `json:"cards"`
}

func startFlashcards(t *testing.T, notes map[string]string) *core {
	t.Helper()
	notes["Term.md"] = termModel
	return startCore(t, notes, map[string]map[string]any{flashcardsPlugin: nil})
}

func (c *core) startSession(t *testing.T, deck string) reviewSession {
	t.Helper()
	var session reviewSession
	request := map[string]any{"vault": c.getVaultState(t).ID, "deck": deck}
	if err := c.call(t.Context(), flashcardsService+"StartSession", request, &session); err != nil {
		t.Fatal(err)
	}
	return session
}

func TestDeckWithoutCardIDsStartsASession(t *testing.T) {
	c := startFlashcards(t, map[string]string{
		"Plants.md": "---\ntype: deck\n---\n\n## Seed\n\n[[Term]]\n\n### Word\n\nSeed\n\n### Meaning\n\nA plant before it grows\n",
	})

	session := c.startSession(t, "Plants.md")

	if len(session.Cards) != 1 {
		t.Fatalf("the session has %d cards, want the one of the deck", len(session.Cards))
	}
	card := session.Cards[0]
	if !strings.Contains(card.Front, "Seed") || !strings.Contains(card.Back, "A plant before it grows") {
		t.Errorf("the card shows %q and %q", card.Front, card.Back)
	}
	if text := readNote(t, c, "Plants.md"); !strings.Contains(text, "## Seed ^"+card.CardID+"\n") {
		t.Errorf("the deck holds %q, want the card id %q", text, card.CardID)
	}
}

func TestReviewIsCountedAfterARestart(t *testing.T) {
	c := startFlashcards(t, map[string]string{"Plants.md": "---\ntype: deck\n---\n" + seedCard})
	session := c.startSession(t, "Plants.md")
	if len(session.Cards) != 1 {
		t.Fatalf("the session has %d cards, want the one of the deck", len(session.Cards))
	}
	vault := c.getVaultState(t).ID
	review := map[string]any{
		"vault": vault, "run": session.Run, "rating": "good",
		"cardId": session.Cards[0].CardID, "template": session.Cards[0].Template,
	}
	if err := c.call(t.Context(), flashcardsService+"RecordReview", review, &struct{}{}); err != nil {
		t.Fatal(err)
	}

	c.restart(t)

	var days struct {
		Reviewed int `json:"reviewed"`
	}
	if err := c.call(t.Context(), flashcardsService+"ListReviewDays", map[string]any{"vault": vault}, &days); err != nil {
		t.Fatal(err)
	}
	if days.Reviewed != 1 {
		t.Errorf("%d reviews are counted after the restart, want 1", days.Reviewed)
	}
}

func TestPresetAppliesToTheDeckThatLinksToIt(t *testing.T) {
	c := startFlashcards(t, map[string]string{
		"Slow.md": "---\ntype: preset\ngoal: retention\nnew_a_day: 1\nreviews_a_day: 0\nminutes_a_day: 0\n---\n\n# Slow\n",
		"Plants.md": "---\ntype: deck\nlinks:\n  - to: Slow\n    role: ref\n    type: preset\n---\n" +
			seedCard + rootCard,
		"Tools.md": "---\ntype: deck\n---\n\n## Spade ^3f4g5h6j7k\n\n[[Term]]\n\n### Word\n\nSpade\n\n### Meaning\n\nA tool to dig\n",
	})
	var preset struct {
		Preset struct {
			Settings json.RawMessage `json:"settings"`
		} `json:"preset"`
	}
	if err := c.call(t.Context(), flashcardsService+"ReadPreset", map[string]any{"path": "Slow.md"}, &preset); err != nil {
		t.Fatal(err)
	}

	var projection struct {
		Curve struct {
			Decks int `json:"decks"`
			Cards int `json:"cards"`
		} `json:"curve"`
	}
	request := map[string]any{"path": "Slow.md", "settings": preset.Preset.Settings}
	if err := c.call(t.Context(), flashcardsService+"ComputeCurve", request, &projection); err != nil {
		t.Fatal(err)
	}

	if got := projection.Curve; got.Decks != 1 || got.Cards != 2 {
		t.Errorf("the preset has %d decks and %d cards, want the 1 deck that links to it and its 2 cards", got.Decks, got.Cards)
	}
	if session := c.startSession(t, "Plants.md"); len(session.Cards) != 1 {
		t.Errorf("the session of the deck has %d cards, want the 1 new card a day of the preset", len(session.Cards))
	}
}
