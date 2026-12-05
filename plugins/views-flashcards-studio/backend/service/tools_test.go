package service_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// The operations an agent uses on a deck: the cards of a file are read as cards,
// one is added, changed or removed, and the file is written back with the wikilink
// under each heading and every untouched card byte-for-byte unchanged. These tests
// cover those operations.

const animalCardModel = "---\ntype: card-model\nfields:\n  - Name\n  - Height\n  - Life span\n---\n\n" +
	"## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n"

const toolsDeck = "---\ntype: deck\n---\n\n" +
	"# Camelids\n\n" +
	"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
	"## Alpaca ^3n8vr4tqch\n\nsomebody's prose\n\n### Name\n\nAlpaca\n\n### Height\n\nabout 36\"\n"

// The card ids the two cards of the deck carry, which is how every tool addresses
// them.
const (
	llama  = "k7m2xq9fzp"
	alpaca = "3n8vr4tqch"
)

func vault() map[string]string {
	return map[string]string{
		"Animal.md":  animalCardModel,
		"Animals.md": toolsDeck,
		"Entropy.md": "# Entropy\n",
	}
}

// card is one card as card_read answered with it.
type card struct {
	CardID    string `json:"cardId"`
	Section   int    `json:"sectionIndex"`
	CardModel string `json:"cardModel"`
	Values    []struct {
		Field string `json:"field"`
		Text  string `json:"text"`
	} `json:"values"`
}

// cards is what card_read answered.
type cards struct {
	Cards    []card   `json:"cards"`
	Sections []string `json:"sections"`
	Total    int      `json:"total"`
	Problems []struct {
		Card    int    `json:"cardIndex"`
		Message string `json:"message"`
	} `json:"problems"`
	Fingerprint string `json:"fingerprint"`
}

func getFieldText(c card, field string) string {
	for _, v := range c.Values {
		if v.Field == field {
			return v.Text
		}
	}
	return ""
}

func readCards(t *testing.T, s *session, args map[string]any) cards {
	t.Helper()
	return call[cards](t, s, "card_read", args)
}

func readVaultFile(t *testing.T, v domain.Vault, path string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(v.Path, filepath.FromSlash(path)))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// TestADeckIsReadAsCardsAndNotAsMarkdown. The tool returns the fields the
// user filled in, named, so nothing has to parse a heading to find them.
func TestADeckIsReadAsCardsAndNotAsMarkdown(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if read.Total != 2 {
		t.Fatalf("the deck came back holding %d cards", read.Total)
	}
	if read.Cards[0].CardID != llama || read.Cards[0].CardModel != "Animal" {
		t.Errorf("the first card came back as %+v", read.Cards[0])
	}
	if len(read.Cards[0].Values) != 2 {
		t.Fatalf("the first card holds %+v", read.Cards[0].Values)
	}
	if got := getFieldText(read.Cards[0], "Height"); got != "about 45\"" {
		t.Errorf("the first card holds %q under Height", got)
	}
	if read.Fingerprint == "" {
		t.Error("a deck was read with nothing to present at the next write of it")
	}
}

// TestADeckTellsAnAgentWhereItsSectionsStand. A deck is divided into sections, so
// an agent that cannot see them writes into a list whose structure it does not
// know.
func TestADeckTellsAnAgentWhereItsSectionsStand(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if len(read.Sections) != 1 || read.Sections[0] != "Camelids" {
		t.Fatalf("the deck came back with the sections %+v", read.Sections)
	}
	for item, target := range read.Cards {
		if target.Section != 0 {
			t.Errorf("card %d in section %d, unexpected", item, target.Section)
		}
	}
}

// TestAFaultStandsAgainstTheCardItIsAbout. A card is addressed by its position,
// so an error identifies the card it concerns.
func TestAFaultExistsAgainstTheCardItIsAbout(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if len(read.Problems) != 1 {
		t.Fatalf("the deck came back with %d problems: %+v", len(read.Problems), read.Problems)
	}
	pos := read.Problems[0].Card
	if pos < 0 || pos >= len(read.Cards) {
		t.Fatalf("fault reported for card %d, deck count %d", pos, len(read.Cards))
	}
	if name := getFieldText(read.Cards[pos], "Name"); name != "Alpaca" {
		t.Errorf("expected fault against %q, got %q", "Alpaca", name)
	}
}

// TestADeckAnswersARunOfItsCardsAndSaysHowManyItHolds. A limit that truncates
// in silence reads as "that is everything".
func TestADeckAnswersARunOfItsCardsAndReturnsHowManyItContains(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md", "limit": 1})
	if len(read.Cards) != 1 {
		t.Fatalf("a call asking for one card came back with %d", len(read.Cards))
	}
	if read.Total != 2 {
		t.Errorf("the deck holds two cards and the answer says %d", read.Total)
	}
	if read.Cards[0].CardID != llama {
		t.Errorf("the run began at %q", read.Cards[0].CardID)
	}

	on := readCards(t, session, map[string]any{"path": "Animals.md", "offset": 1, "limit": 1})
	if len(on.Cards) != 1 || on.Cards[0].CardID != alpaca {
		t.Errorf("the next run came back as %+v", on.Cards)
	}

	if response := getToolError(t, session, "card_read", map[string]any{
		"path": "Animals.md", "limit": 500,
	}); !strings.Contains(response, "at most") {
		t.Errorf("a call over the ceiling was answered %q", response)
	}
}

// TestADeckAnswersWithTheOneCardAMarkAddresses. A deck holds any number of cards,
// and an agent that identifies the card it needs reads only that card.
func TestADeckAnswersWithTheOneCardAMarkAddresses(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md", "cardId": alpaca})
	if len(read.Cards) != 1 {
		t.Fatalf("a call naming one card came back with %d", len(read.Cards))
	}
	if read.Cards[0].CardID != alpaca {
		t.Errorf("the card that came back is %+v", read.Cards[0])
	}
	if got := getFieldText(read.Cards[0], "Name"); got != "Alpaca" {
		t.Errorf("the card holds %q under Name", got)
	}
	if read.Total != 2 {
		t.Errorf("the deck holds two cards and the answer says %d", read.Total)
	}
	if read.Fingerprint == "" {
		t.Error("a card was read with nothing to present at the next write of its deck")
	}

	// A card is one card at any position and for any requested count, so the start
	// offset and the length of a run do not change which card is returned.
	past := readCards(t, session, map[string]any{
		"path": "Animals.md", "cardId": alpaca, "offset": 5, "limit": 500,
	})
	if len(past.Cards) != 1 || past.Cards[0].CardID != alpaca {
		t.Errorf("a card asked for past the end of the deck came back as %+v", past.Cards)
	}
}

// TestDeckRead_ReturnsRequestedFieldsOnly. A card holds every field written under
// it, and a call that requests one field receives only that field.
func TestDeckRead_ReturnsRequestedFieldsOnly(t *testing.T) {
	session, _ := newSession(t, vault())

	read := readCards(t, session, map[string]any{
		"path": "Animals.md", "fields": []string{"Name"},
	})
	if len(read.Cards) != 2 {
		t.Fatalf("the deck came back with %d cards", len(read.Cards))
	}
	for item, one := range read.Cards {
		if len(one.Values) != 1 || one.Values[0].Field != "Name" {
			t.Errorf("card %d came back holding %+v", item, one.Values)
		}
	}
	if got := getFieldText(read.Cards[0], "Name"); got != "Llama" {
		t.Errorf("the first card holds %q under Name", got)
	}

	// A card carrying none of them is a card, and is returned as one.
	none := readCards(t, session, map[string]any{
		"path": "Animals.md", "cardId": llama, "fields": []string{"Life span"},
	})
	if len(none.Cards) != 1 || none.Cards[0].CardID != llama {
		t.Fatalf("the card came back as %+v", none.Cards)
	}
	if len(none.Cards[0].Values) != 0 {
		t.Errorf("a card carrying none of the fields came back holding %+v", none.Cards[0].Values)
	}
}

// TestReadingACardOfAMarkTheDeckHasNotGotIsRefused. A card id that matches no card
// returns the same error as the writing tools.
func TestReadingACardOfAMarkTheDeckHasNotGotIsRefused(t *testing.T) {
	session, _ := newSession(t, vault())

	if response := getToolError(t, session, "card_read", map[string]any{
		"path": "Animals.md", "cardId": "zzzzzzzzzz",
	}); !strings.Contains(response, "card not found") {
		t.Errorf("reading a card the deck has not got was answered %q", response)
	}
}

// TestACardIsAddedWithTheWikilinkThatNamesItsCardModel. A card is cut by the
// card model that link names, and one written under no link is cut by none.
func TestACardIsAddedWithTheWikilinkThatNamesItsCardModel(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_add", map[string]any{
		"path": "Animals.md", "cardModel": "Animal",
		"values": []map[string]string{
			{"field": "Name", "text": "Vicuña"},
			{"field": "Height", "text": "about 34\""},
		},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if !strings.Contains(content, "[[Animal]]\n\n### Name\n\nVicuña\n\n### Height\n\nabout 34\"\n") {
		t.Errorf("the card was written as %q", content)
	}
	// The heading is the first field read back, and the card id is what the card
	// is from now on.
	if !strings.Contains(content, "## Vicuña ^") {
		t.Errorf("card heading = %q, unexpected", content)
	}
	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if read.Total != 3 || read.Cards[2].CardModel != "Animal" {
		t.Errorf("the deck now holds %+v", read.Cards)
	}
	if read.Cards[2].CardID == "" {
		t.Error("the card just written carries no card id, so nothing can address it")
	}
}

// TestACardAddedComesBackUnderTheMarkItIsAddressedBy. The write assigns the card
// id, so the write response must include it: without it, an agent adding a card to
// a deck of many cards cannot address the card it wrote.
func TestACardAddedReachesBackBelowTheMarkItIsAddressedBy(t *testing.T) {
	session, _ := newSession(t, vault())

	made := call[struct {
		Path        string `json:"path"`
		Fingerprint string `json:"fingerprint"`
		Cards       int    `json:"total"`
		CardID      string `json:"cardId"`
	}](t, session, "card_add", map[string]any{
		"path": "Animals.md", "cardModel": "Animal",
		"values":      []map[string]string{{"field": "Name", "text": "Vicuña"}},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})
	if made.CardID == "" || made.Path != "Animals.md" || made.Fingerprint == "" || made.Cards != 3 {
		t.Fatalf("unexpected card_add outcome: %+v", made)
	}

	// The card id addresses that card and no other.
	call[map[string]any](t, session, "card_edit", map[string]any{
		"path": "Animals.md", "cardId": made.CardID,
		"values":      []map[string]string{{"field": "Height", "text": "about 34\""}},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})
	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if read.Total != 3 || read.Cards[2].CardID != made.CardID {
		t.Fatalf("the deck holds %+v", read.Cards)
	}
	if getFieldText(read.Cards[2], "Height") != "about 34\"" {
		t.Errorf("the edit reached %+v", read.Cards)
	}
}

// TestACardOfAMarkTwoCardsCarryIsNotWrittenTo. Both cards are returned by a read,
// so a caller can request the second one; the tool cannot determine which of the
// two the caller means, and writing to either could overwrite the wrong card or
// delete it irrecoverably. The write returns an error.
func TestACardOfAMarkTwoCardsCarryIsNotSavedTo(t *testing.T) {
	copied := "---\ntype: deck\n---\n\n" +
		"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n" +
		"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 46\"\n"
	session, v := newSession(t, map[string]string{"Animal.md": animalCardModel, "Animals.md": copied})

	if response := getToolError(t, session, "card_edit", map[string]any{
		"path": "Animals.md", "cardId": llama,
		"values":      []map[string]string{{"field": "Height", "text": "about 47\""}},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(response, "two cards") {
		t.Errorf("editing one of two cards of a card id was answered %q", response)
	}
	if responseVal := getToolError(t, session, "card_remove", map[string]any{
		"path": "Animals.md", "cardId": llama,
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(responseVal, "two cards") {
		t.Errorf("removing one of two cards of a card id was answered %q", responseVal)
	}
	if content := readVaultFile(t, v, "Animals.md"); content != copied {
		t.Errorf("the deck was written anyway: %q", content)
	}
}

// TestCardAdd_UsesRequestedSection. A deck is divided into sections, so an agent
// writing into it names the section a card belongs to.
func TestCardAdd_UsesRequestedSection(t *testing.T) {
	session, v := newSession(t, map[string]string{
		"Animal.md": animalCardModel,
		"Animals.md": "---\ntype: deck\n---\n\n" +
			"# Camelids\n\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n" +
			"# Others\n\n## Bison ^p4r7t2wxk9\n\n[[Animal]]\n\n### Name\n\nBison\n",
	})

	call[map[string]any](t, session, "card_add", map[string]any{
		"path": "Animals.md", "cardModel": "Animal", "sectionIndex": 0,
		"values":      []map[string]string{{"field": "Name", "text": "Vicuña"}},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if !strings.Contains(content, "Vicuña ^") || !strings.Contains(content, "# Others\n\n## Bison") {
		t.Fatalf("the deck was written as %q", content)
	}
	if strings.Index(content, "Vicuña") > strings.Index(content, "# Others") {
		t.Errorf("expected card in first section before second section: %q", content)
	}

	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if read.Total != 3 || read.Cards[1].Section != 0 {
		t.Errorf("the deck now holds %+v", read.Cards)
	}
	if response := getToolError(t, session, "card_add", map[string]any{
		"path": "Animals.md", "cardModel": "Animal", "sectionIndex": 7,
		"values":      []map[string]string{{"field": "Name", "text": "Guanaco"}},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(response, "section") {
		t.Errorf("a card asked into a section the deck has not got was answered %q", response)
	}
}

// TestASectionIsMadeThroughTheTools. A deck can be divided into sections, and the
// tools are served as one set, so an agent can create a section too.
func TestASectionIsMadeThroughTheTools(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_section_add", map[string]any{
		"path": "Animals.md", "name": "Others",
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	if content := readVaultFile(t, v, "Animals.md"); !strings.HasSuffix(content, "\n# Others\n") {
		t.Errorf("the section was written as %q", content)
	}
	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	if len(read.Sections) != 2 || read.Sections[1] != "Others" {
		t.Errorf("the deck came back with the sections %+v", read.Sections)
	}
	if read.Total != 2 {
		t.Errorf("making a section moved cards: the deck holds %d", read.Total)
	}
}

// TestACardIsEditedAndTheCardsBesideItAreLeftAlone. The prose written under
// another card's wikilink is user content, and an edit does not move it.
func TestACardIsEditedAndTheCardsAdjacentItAreLeftAlone(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_edit", map[string]any{
		"path": "Animals.md", "cardId": llama,
		"values": []map[string]string{
			{"field": "Height", "text": "about 46\""},
			{"field": "Life span", "text": "about 20 years"},
		},
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if !strings.Contains(content, "### Height\n\nabout 46\"\n") {
		t.Errorf("the value was written as %q", content)
	}
	if !strings.Contains(content, "### Life span\n\nabout 20 years\n") {
		t.Errorf("a field the card did not carry was written as %q", content)
	}
	if !strings.Contains(content, "## Alpaca ^"+alpaca+"\n\nsomebody's prose\n") {
		t.Errorf("the card beside it came back as %q", content)
	}
}

// An agent removes a field from a card. card_edit only writes a value, and an
// empty value leaves an empty field.
func TestAFieldIsTakenOffACardAndTheOthersStay(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_value_remove", map[string]any{
		"path": "Animals.md", "cardId": llama, "field": "Height",
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if strings.Contains(content, "## Llama ^"+llama+"\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height") {
		t.Errorf("the field is still on the card: %q", content)
	}
	if !strings.Contains(content, "## Llama ^"+llama+"\n\n[[Animal]]\n\n### Name\n\nLlama\n") {
		t.Errorf("the field the call did not name came back as %q", content)
	}
	// The card cut by the same card model goes on carrying its own value, and the
	// card model goes on declaring the field.
	if !strings.Contains(content, "## Alpaca ^"+alpaca+
		"\n\nsomebody's prose\n\n### Name\n\nAlpaca\n\n### Height\n\nabout 36\"\n") {
		t.Errorf("the card beside it came back as %q", content)
	}
	if got := readVaultFile(t, v, "Animal.md"); got != animalCardModel {
		t.Errorf("the card model was rewritten as %q", got)
	}
	if response := getToolError(t, session, "card_value_remove", map[string]any{
		"path": "Animals.md", "cardId": llama, "field": "Height",
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(response, "no value") {
		t.Errorf("taking a field off twice was answered %q", response)
	}
}

func TestACardIsRemovedAndNothingElseIs(t *testing.T) {
	session, v := newSession(t, vault())

	call[map[string]any](t, session, "card_remove", map[string]any{
		"path": "Animals.md", "cardId": llama,
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	})

	content := readVaultFile(t, v, "Animals.md")
	if strings.Contains(content, "## Llama") {
		t.Errorf("the card is still in the file: %q", content)
	}
	if !strings.Contains(content,
		"## Alpaca ^3n8vr4tqch\n\nsomebody's prose\n\n### Name\n\nAlpaca\n\n### Height\n\nabout 36\"\n") {
		t.Errorf("the card beside it came back as %q", content)
	}
	if response := getToolError(t, session, "card_remove", map[string]any{
		"path": "Animals.md", "cardId": llama,
		"fingerprint": deckFingerprint(t, session, "Animals.md"),
	}); !strings.Contains(response, "card not found") {
		t.Errorf("removing a card twice was answered %q", response)
	}
}

// TestAWriteIsRefusedOverAnEditNobodySaw. A manual edit of the deck takes
// precedence over an agent write based on a stale read, which returns an error.
func TestAWriteIsRefusedOverAnEditThatWasNeverRead(t *testing.T) {
	session, v := newSession(t, vault())

	read := readCards(t, session, map[string]any{"path": "Animals.md"})
	theirs := toolsDeck + "\n## Guanaco\n\n[[Animal]]\n\n### Height\n\nabout 43\"\n"
	if err := os.WriteFile(filepath.Join(v.Path, "Animals.md"), []byte(theirs), 0o644); err != nil {
		t.Fatal(err)
	}

	response := getToolError(t, session, "card_add", map[string]any{
		"path": "Animals.md", "cardModel": "Animal",
		"values":      []map[string]string{{"field": "Name", "text": "Vicuña"}},
		"fingerprint": read.Fingerprint,
	})
	if !strings.Contains(response, "changed") {
		t.Errorf("a write over an edit nobody saw was answered %q", response)
	}
	if content := readVaultFile(t, v, "Animals.md"); content != theirs {
		t.Errorf("the deck on disk is now %q", content)
	}
}
