package format_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

// Every field is written under a heading of its own, the first included, and
// the heading line carries the card's id.
func TestAddCard(t *testing.T) {
	f, err := format.OpenDeck([]byte(deck))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.AddCard(format.Card{
		Heading:       "Alpaca",
		CardID:        "m9n8b7v6c5",
		CardModelLink: "Animal",
		Preamble:      "From the same trip.",
		Values: []format.Value{
			{Field: "Name", Text: "Alpaca"},
			{Field: "Height", Text: "about 35\""},
			{Field: "Life span", Text: ""},
		},
	}); err != nil {
		t.Fatalf("add: %v", err)
	}

	want := deck + "\n## Alpaca ^m9n8b7v6c5\n\n[[Animal]]\n\nFrom the same trip.\n\n" +
		"### Name\n\nAlpaca\n\n### Height\n\nabout 35\"\n\n### Life span\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("card added wrong\n want %q\n  got %q", want, got)
	}

	card, err := f.BuildDeck(domain.FileStat{}).FindCard("m9n8b7v6c5")
	if err != nil {
		t.Fatalf("the card that was written cannot be read back: %v", err)
	}
	if card.Heading != "Alpaca" || card.CardModelLink != "Animal" ||
		card.Preamble != "From the same trip." {
		t.Errorf("card = %+v", card)
	}
	if got := fieldsOf(card); !slices.Equal(got, []string{"Name", "Height", "Life span"}) {
		t.Errorf("fields = %v", got)
	}
}

// A heading is a projection and a card id is given where the deck is written, so
// a card passed with neither is written with neither.
func TestAddCardWithNoHeadingAndNoMark(t *testing.T) {
	f, err := format.OpenDeck([]byte(deck))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.AddCard(format.Card{CardModelLink: "Animal"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if want := deck + "\n##\n\n[[Animal]]\n"; string(f.Bytes()) != want {
		t.Errorf("card added wrong\n want %q\n  got %q", want, string(f.Bytes()))
	}
}

// A field renamed in a card model is renamed in the cards that card model cuts, and
// the value under the heading is left as it was.
func TestRenameFieldReachesTheCardsOfThatCardModelAlone(t *testing.T) {
	f, err := format.OpenDeck([]byte(deck))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.SetValue(compost, "Height", "no such thing"); err != nil {
		t.Fatalf("set: %v", err)
	}

	renamed, err := f.RenameField(
		map[string]string{"Animal": "Animal.md", "Term": "Term.md"},
		"Animal.md", "Height", "Shoulder height")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed != 1 {
		t.Errorf("renamed = %d, want the one card cut by that card model", renamed)
	}

	deck := f.BuildDeck(domain.FileStat{})
	llama := deck.Cards[0]
	if got := fieldsOf(llama); !slices.Equal(got, []string{"Life span", "Shoulder height"}) {
		t.Errorf("fields = %v", got)
	}
	if got, _ := llama.Value("Shoulder height"); got != "about 45\"" {
		t.Errorf("the value moved with the heading: %q", got)
	}
	// The card of another card model keeps the field of that name.
	other := deck.Cards[1]
	if got, ok := other.Value("Height"); !ok || got != "no such thing" {
		t.Errorf("a card of another card model was renamed: %v", fieldsOf(other))
	}
}

const cardModel = "---\n" +
	"type: card-model\n" +
	"mine: keep me verbatim\n" +
	"fields:\n" +
	"  - Name\n" +
	"  - Height\n" +
	"  - Life span\n" +
	"---\n" +
	"\n" +
	"## Recognize\n" +
	"\n" +
	"### Front\n" +
	"\n" +
	"{{Name}}\n" +
	"\n" +
	"### Back\n" +
	"\n" +
	"{{Height}}\n" +
	"\n" +
	"## Name it\n" +
	"\n" +
	"### Front\n" +
	"\n" +
	"Which animal is {{Height}}?\n" +
	"\n" +
	"### Back\n" +
	"\n" +
	"{{Name}}\n"

// A field is added, renamed and taken away in the frontmatter, and the keys
// around it come out of every one of those as the bytes they went in as.
func TestWritingFieldsPreservesTheRestOfTheFrontmatterAlone(t *testing.T) {
	f, err := format.OpenCardModel([]byte(cardModel))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.SetFields([]string{"Name", "Height", "Life span", "Weight"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	if err := f.RenameField("Height", "Shoulder height"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	want := strings.Replace(cardModel,
		"fields:\n  - Name\n  - Height\n  - Life span\n",
		"fields:\n  - Name\n  - Shoulder height\n  - Life span\n  - Weight\n", 1)
	want = strings.ReplaceAll(want, "{{Height}}", "{{Shoulder height}}")
	if got := string(f.Bytes()); got != want {
		t.Errorf("fields written wrong\n want %q\n  got %q", want, got)
	}
	if got := f.Fields(); !slices.Equal(got, []string{"Name", "Shoulder height", "Life span", "Weight"}) {
		t.Errorf("fields = %v", got)
	}

	// A field's name is written where the card model declares it and in the braces
	// of every template that places it, so the card model that comes out declares what
	// its templates place.
	n := markdown.Parse(domain.FileStat{Path: "Animal.md"}, f.Bytes())
	read := format.ReadCardModel(n)
	if !slices.Equal(read.Fields, []string{"Name", "Shoulder height", "Life span", "Weight"}) {
		t.Errorf("read fields = %v", read.Fields)
	}
	for _, p := range read.Problems {
		if p.Fault == format.FaultPlaceholder {
			t.Errorf("a template places a name the card model does not declare: %+v", p)
		}
	}
}

// A card model declaring no such field is not written to.
func TestRenamingAnUndeclaredField(t *testing.T) {
	f, err := format.OpenCardModel([]byte(cardModel))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.RenameField("Girth", "Waist"); !errors.Is(err, format.ErrNoSuchField) {
		t.Fatalf("rename = %v, want it rejected", err)
	}
	if got := string(f.Bytes()); got != cardModel {
		t.Errorf("the file was written: %q", got)
	}
}

// A field's name is unique in the card model, so a name the card model already
// declares is not written: the file would declare it twice, every template would
// place the same field, and the values under the old heading would be displayed by
// no template.
func TestRenamingAFieldOntoAFieldTheCardModelDeclares(t *testing.T) {
	f, err := format.OpenCardModel([]byte(cardModel))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.RenameField("Height", "Life span"); !errors.Is(err, format.ErrFieldTaken) {
		t.Fatalf("rename = %v, want it rejected", err)
	}
	if got := string(f.Bytes()); got != cardModel {
		t.Errorf("the file was written: %q", got)
	}
}

// A template is written with the sides it has. A template missing one is a template that
// lays out nothing, and it is still that template once it has been written.
func TestATemplateIsSavedWithTheSidesItHas(t *testing.T) {
	f, err := format.OpenCardModel([]byte(cardModel))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.AddTemplate(format.CardTemplate{Name: "Half a template", Front: "Where does {{Name}} live?"}); err != nil {
		t.Fatalf("add: %v", err)
	}

	want := cardModel + "\n## Half a template\n\n### Front\n\nWhere does {{Name}} live?\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("template written wrong\n want %q\n  got %q", want, got)
	}

	read := format.ReadCardModel(markdown.Parse(domain.FileStat{Path: "Animal.md"}, f.Bytes()))
	var missing int
	for _, p := range read.Problems {
		if p.Fault == format.FaultTemplateSide {
			missing++
		}
	}
	if missing != 1 {
		t.Errorf("problems = %+v, want the template that lays out nothing reported", read.Problems)
	}
}

// The wikilink under a card's heading is an ordinary link, so a card is cut by
// the note that link lands on, whatever the brackets spell.
func TestACardIsSplitByWhatItsLinkPointsAt(t *testing.T) {
	content := "---\ntype: deck\n---\n\n## Llama\n\n[[Animal|the beast]]\n\n### Height\n\nabout 45\"\n"
	f, err := format.OpenDeck([]byte(content))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	renamed, err := f.RenameField(
		map[string]string{"Animal|the beast": "cards/Animal.md"},
		"cards/Animal.md", "Height", "Shoulder height")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if renamed != 1 {
		t.Fatalf("renamed = %d, want the card the link points at", renamed)
	}
	if got := f.BuildDeck(domain.FileStat{}).Cards[0]; got.CardModelLink != "Animal|the beast" {
		t.Errorf("the link was rewritten: %q", got.CardModelLink)
	}
}

// A machine must not choose between two cards of one card id: which of the two a
// person meant is a thing only they know, and a write that guesses puts what
// they typed into the other one.
func TestSetValue_ErrorsOnDuplicateCardID(t *testing.T) {
	raw := "---\ntype: deck\n---\n" +
		"\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Height\n\nabout 45\"\n" +
		"\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Height\n\nabout 46\"\n"
	f, err := format.OpenDeck([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.SetValue("k7m2xq9fzp", "Height", "about 47\""); !errors.Is(err, format.ErrTwoCards) {
		t.Errorf("set = %v, want ErrTwoCards", err)
	}
	if string(f.Bytes()) != raw {
		t.Error("a card was written anyway")
	}
	if _, err := f.BuildDeck(domain.FileStat{}).FindCard("k7m2xq9fzp"); !errors.Is(err, format.ErrTwoCards) {
		t.Errorf("card = %v, want ErrTwoCards", err)
	}
}

// A heading is one line. A heading composed with a break in it carries the
// lines under it into the file, where the next read takes a second `##` for a
// second card and gives it a card id.
func TestAHeadingAndASectionsNameAreSplitAtTheFirstBreak(t *testing.T) {
	f, err := format.OpenDeck([]byte("---\ntype: deck\n---\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.AddCard(format.Card{
		Heading:       "Question\n\n## Injected ^k7m2xq9fzp\n\n[[Term]]\n\n### Q\n\nsmuggled",
		CardModelLink: "Animal",
	}); err != nil {
		t.Fatalf("add: %v", err)
	}
	if err := f.AddSection(format.Section{Name: "Roots\n\n## Also injected"}); err != nil {
		t.Fatalf("add: %v", err)
	}

	read := f.BuildDeck(domain.FileStat{})
	if len(read.Cards) != 1 {
		t.Fatalf("cards = %+v, want the one card that was written", read.Cards)
	}
	if read.Cards[0].Heading != "Question" {
		t.Errorf("heading = %q, want it cut at the first break", read.Cards[0].Heading)
	}
	if len(read.Sections) != 1 || read.Sections[0].Name != "Roots" {
		t.Errorf("sections = %+v, want the one that was written", read.Sections)
	}
}

// A field's name is a heading too, so a break in one is cut where a break in a
// card's heading is.
func TestAFieldsNameIsSplitAtTheFirstBreak(t *testing.T) {
	f, err := format.OpenDeck([]byte("---\ntype: deck\n---\n"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.AddCard(format.Card{
		Heading:       "Question",
		CardModelLink: "Animal",
		Values: []format.Value{{
			Field: "Answer\n\n## Injected ^k7m2xq9fzp\n\n[[Term]]",
			Text:  "smuggled",
		}},
	}); err != nil {
		t.Fatalf("add: %v", err)
	}

	read := f.BuildDeck(domain.FileStat{})
	if len(read.Cards) != 1 {
		t.Fatalf("cards = %+v, want the one card that was written", read.Cards)
	}
	if got := read.Cards[0].Values; len(got) != 1 || got[0].Field != "Answer" {
		t.Errorf("values = %+v, want the one field, cut at the first break", got)
	}
}

// Nothing follows the last section, so taking its heading away leaves the break
// the file ends with and no blank line above it.
func TestRemovingTheLastSectionPreservesNoBlankLine(t *testing.T) {
	raw := "---\ntype: deck\n---\n\n# The ones with fur\n\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n" +
		"\n# The ones without\n"
	f, err := format.OpenDeck([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.RemoveSection(1); err != nil {
		t.Fatalf("remove: %v", err)
	}
	want := "---\ntype: deck\n---\n\n# The ones with fur\n\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n"
	if got := string(f.Bytes()); got != want {
		t.Errorf("section removed wrong\n want %q\n  got %q", want, got)
	}
}

// The card id is created where the deck is made whole, so the operation reports
// which card received which id.
func TestWholeReturnsWhichCardsItGave(t *testing.T) {
	body := "\n## Llama\n\n[[Animal]]\n\n### Name\n\nLlama\n" +
		"\n## Alpaca ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nAlpaca\n" +
		"\n## Vicuña\n\n[[Animal]]\n\n### Name\n\nVicuña\n"
	ids := []format.ID{"zpqrstvwxy", "m9n8b7v6c5"}
	createID := func() format.ID {
		out := ids[0]
		ids = ids[1:]
		return out
	}

	_, provided := format.AssignCardIDs(body, map[string]format.CardModel{
		"Animal": {Fields: []string{"Name"}},
	}, createID)
	want := []format.CardID{{Card: 0, CardID: "m9n8b7v6c5"}, {Card: 2, CardID: "zpqrstvwxy"}}
	if !slices.Equal(provided, want) {
		t.Errorf("given = %+v, want %+v", provided, want)
	}
}

// A deck's body is the preamble as it arrived, its sections and its cards in
// the order they stand, and the tail below the last value. A section no card
// is placed under is written at its current position.
func TestDeckBodyWritesTheSectionsNoCardExistsBelow(t *testing.T) {
	body, err := format.BuildDeckBody(format.Deck{
		Preamble: "Cards I am learning.",
		Sections: []format.Section{{Name: "Empty"}, {Name: "The ones with fur"}, {Name: "Last"}},
		Cards: []format.Card{{
			Heading: "Llama", CardID: "k7m2xq9fzp", CardModelLink: "Animal", Section: 1,
			Values: []format.Value{{Field: "Name", Text: "Llama"}},
		}},
	})
	if err != nil {
		t.Fatalf("body: %v", err)
	}
	want := "Cards I am learning.\n\n# Empty\n\n# The ones with fur\n\n## Llama ^k7m2xq9fzp\n\n" +
		"[[Animal]]\n\n### Name\n\nLlama\n\n# Last"
	if body != want {
		t.Errorf("body\n want %q\n  got %q", want, body)
	}
}

// A card in a section the deck does not hold fails. Writing it under the last
// section would move a card between sections silently.
func TestDeckBody_ErrorsOnUnknownSection(t *testing.T) {
	_, err := format.BuildDeckBody(format.Deck{
		Sections: []format.Section{{Name: "One"}, {Name: "Two"}},
		Cards:    []format.Card{{Heading: "Llama", CardModelLink: "Animal", Section: 99}},
	})
	if !errors.Is(err, format.ErrNoSuchSection) {
		t.Errorf("body = %v, want ErrNoSuchSection", err)
	}
}
