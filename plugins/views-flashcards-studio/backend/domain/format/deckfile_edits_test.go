package format_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

func getRoughDeck() string {
	return strings.ReplaceAll(
		"Cards I am learning.\n\n\n"+
			"# The ones with fur\n\n"+
			"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\nabout 45\"\n\n"+
			"## Alpaca ^3n8vr4tqch\n\n[[Animal]]\n\n\nsomebody's prose   \n   \n\n"+
			"### Name\n\n\nAlpaca  \n\n\n### Height\n\nabout 36\"   \n\n\n"+
			"## Vicuna ^9wq2ktr5bd\n\n[[Animal]]\n\n### Name\n\nVicuna \n\n\n### Height\n\nabout 34\"\n\n"+
			"## Guanaco ^5xz1hbn7ty\n\n[[Animal]]\n\n### Name\n\nGuanaco\n\n"+
			"# The ones without\n",
		"\n", "\r\n")
}

// The card ids of the two cards no change below names.
const (
	alpaca = "3n8vr4tqch"
	vicuna = "9wq2ktr5bd"
)

// A deck is a file that is also edited manually, so a change that targets one
// card leaves every other card byte-identical: doubled blank lines, trailing
// whitespace, and the file's line endings.
func TestChangingOneCardPreservesEveryOtherTheBytesItWas(t *testing.T) {
	for name, change := range map[string]func(*format.DeckFile) error{
		"a value written": func(f *format.DeckFile) error {
			return f.SetValue(llama, "Height", "about 46\"")
		},
		"a field the card did not carry": func(f *format.DeckFile) error {
			return f.SetValue(llama, "Life span", "about 20 years")
		},
		"a field taken off": func(f *format.DeckFile) error {
			return f.RemoveValue(llama, "Height")
		},
		"a card model written": func(f *format.DeckFile) error {
			return f.SetCardModel(llama, "Beast")
		},
		"a card removed": func(f *format.DeckFile) error {
			return f.RemoveCard(llama)
		},
		"a card added": func(f *format.DeckFile) error {
			return f.AddCard(format.Card{Heading: "Camel", CardModelLink: "Animal"})
		},
		"a card added under a section": func(f *format.DeckFile) error {
			return f.AddCardUnder(0, format.Card{Heading: "Camel", CardModelLink: "Animal"})
		},
		"a section added": func(f *format.DeckFile) error {
			return f.AddSection(format.Section{Name: "The ones without"})
		},
		"a section renamed": func(f *format.DeckFile) error {
			return f.RenameSection(0, "Furry")
		},
		"a section removed": func(f *format.DeckFile) error {
			return f.RemoveSection(0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			file := format.OpenDeckBody(getRoughDeck())
			if err := change(file); err != nil {
				t.Fatalf("change: %v", err)
			}
			content := file.Body()
			for _, cardID := range []format.ID{alpaca, vicuna} {
				was := cardRun(t, getRoughDeck(), cardID)
				if !strings.Contains(content, was) {
					t.Errorf("the card of %s was rewritten\n was %q\n now %q",
						cardID, was, cardRun(t, content, cardID))
				}
			}
		})
	}
}

func cardRun(t *testing.T, body string, card format.ID) string {
	t.Helper()
	from := strings.Index(body, "## "+getCardHeading(t, body, card))
	if from < 0 {
		t.Fatalf("the body holds no card of the card id %s:\n%s", card, body)
	}
	rest := body[from:]
	if pos := strings.Index(rest[1:], "\n## "); pos >= 0 {
		return rest[:pos+2]
	}
	return rest
}

func getCardHeading(t *testing.T, body string, card format.ID) string {
	t.Helper()
	for line := range strings.SplitSeq(markdown.Normalize(body), "\n") {
		if strings.HasPrefix(line, "## ") && strings.HasSuffix(line, "^"+string(card)) {
			return strings.TrimPrefix(line, "## ")
		}
	}
	t.Fatalf("the body holds no card of the card id %s:\n%s", card, body)
	return ""
}

// A card of a deck that never held one is given the wikilink under its heading,
// and the values it already holds keep their position.
func TestSetCardModelOnACardThatNamedNone(t *testing.T) {
	file := format.OpenDeckBody("## Llama ^k7m2xq9fzp\n\nsomebody's prose\n\n### Name\n\nLlama\n")
	if err := file.SetCardModel(llama, "Animal"); err != nil {
		t.Fatalf("set the card model: %v", err)
	}
	want := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\nsomebody's prose\n\n### Name\n\nLlama\n"
	if got := file.Body(); got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

// Removing the last card of a deck leaves what is above it ending on the one
// break a file ends with.
func TestRemovingTheLastCardPreservesNoBlankLine(t *testing.T) {
	file := format.OpenDeckBody(
		"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n" +
			"## Alpaca ^3n8vr4tqch\n\n[[Animal]]\n\n### Name\n\nAlpaca\n")
	if err := file.RemoveCard(alpaca); err != nil {
		t.Fatalf("remove: %v", err)
	}
	want := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n"
	if got := file.Body(); got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

// A card addressed into a section the deck does not hold fails, as a written
// card does.
func TestAddCardBelowASectionTheDeckDoesNotHold(t *testing.T) {
	file := format.OpenDeckBody(getRoughDeck())
	if err := file.AddCardUnder(9, format.Card{Heading: "Camel"}); !errors.Is(err, format.ErrNoSuchSection) {
		t.Errorf("add = %v, want ErrNoSuchSection", err)
	}
}

// A deck whose frontmatter is never closed holds no prose to write to: every
// change fails with the markdown package's ErrUnterminated, and nothing is
// written.
func TestAChangeToADeckWithUnclosedFrontmatterIsRefused(t *testing.T) {
	raw := "---\ntype: deck\n\n# Fur\n\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n" +
		"## Bare\n\n[[Animal]]\n\n### Name\n\nBare\n"
	cardModels := map[string]format.CardModel{"Animal": {Fields: []string{"Name"}}}
	createID := func() format.ID { return "m9n8b7v6c5" }

	for name, change := range map[string]func(*format.DeckFile) error{
		"whole": func(f *format.DeckFile) error {
			provided, err := f.AssignCardIDs(cardModels, createID)
			if provided != nil {
				t.Errorf("card ids given = %+v, want none", provided)
			}
			return err
		},
		"set a value": func(f *format.DeckFile) error { return f.SetValue(llama, "Name", "Lama") },
		"set a card model": func(f *format.DeckFile) error {
			return f.SetCardModel(llama, "Beast")
		},
		"remove a value": func(f *format.DeckFile) error { return f.RemoveValue(llama, "Name") },
		"remove a card":  func(f *format.DeckFile) error { return f.RemoveCard(llama) },
		"rename a section": func(f *format.DeckFile) error {
			return f.RenameSection(0, "Furred")
		},
		"remove a section": func(f *format.DeckFile) error { return f.RemoveSection(0) },
		"add a section":    func(f *format.DeckFile) error { return f.AddSection(format.Section{Name: "New"}) },
		"add a card":       func(f *format.DeckFile) error { return f.AddCard(format.Card{Heading: "Camel"}) },
		"add a card under": func(f *format.DeckFile) error {
			return f.AddCardUnder(0, format.Card{Heading: "Camel"})
		},
		"rename a field": func(f *format.DeckFile) error {
			n, err := f.RenameField(map[string]string{"Animal": "Animal"}, "Animal", "Name", "Title")
			if n != 0 {
				t.Errorf("renamed %d, want 0", n)
			}
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			f, err := format.OpenDeck([]byte(raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if err := change(f); !errors.Is(err, markdown.ErrUnterminated) {
				t.Errorf("err = %v, want ErrUnterminated", err)
			}
			if string(f.Bytes()) != raw {
				t.Error("a rejected change was written anyway")
			}
		})
	}
}

// Making a deck whole through its file writes the card ids into the file and
// reports which cards were assigned one.
func TestDeckFileWholeWritesTheMarksItProduces(t *testing.T) {
	f := format.OpenDeckBody("## Llama\n\n[[Animal]]\n\n### Name\n\nLlama\n")
	provided, err := f.AssignCardIDs(map[string]format.CardModel{"Animal": {Fields: []string{"Name"}}},
		func() format.ID { return "m9n8b7v6c5" })
	if err != nil {
		t.Fatalf("whole: %v", err)
	}
	if want := []format.CardID{{Card: 0, CardID: "m9n8b7v6c5"}}; !slices.Equal(provided, want) {
		t.Errorf("given = %+v, want %+v", provided, want)
	}
	if want := "## Llama ^m9n8b7v6c5\n\n[[Animal]]\n\n### Name\n\nLlama\n"; f.Body() != want {
		t.Errorf("body\n want %q\n  got %q", want, f.Body())
	}
}

// A card that cannot be found fails before anything is written, whatever the
// requested change.
func TestSetCardModelAndRemoveCardOfACardTheDeckDoesNotHold(t *testing.T) {
	body := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n"
	f := format.OpenDeckBody(body)
	if err := f.SetCardModel("wxyz01234t", "Animal"); !errors.Is(err, format.ErrNoSuchCard) {
		t.Errorf("set card model = %v, want ErrNoSuchCard", err)
	}
	if err := f.RemoveCard("wxyz01234t"); !errors.Is(err, format.ErrNoSuchCard) {
		t.Errorf("remove card = %v, want ErrNoSuchCard", err)
	}
	if f.Body() != body {
		t.Error("a card that is not there was written anyway")
	}
}

// Card ids of the cards the tests below write explicitly.
const (
	cardIDA = "aaaaaaaaaa"
	cardIDB = "bbbbbbbbbb"
)

// Taking the only card of a deck away leaves an empty deck, and taking the last
// card away from under one character of prose leaves that character on the one
// break a file ends with.
func TestRemovingTheLastCardAtTheTopOfTheBody(t *testing.T) {
	for name, one := range map[string]struct{ raw, want string }{
		"the only card":    {"## Llama ^aaaaaaaaaa\n\n[[Animal]]\n", ""},
		"one character up": {"x\n\n## Llama ^aaaaaaaaaa\n", "x\n"},
	} {
		t.Run(name, func(t *testing.T) {
			f := format.OpenDeckBody(one.raw)
			if err := f.RemoveCard(cardIDA); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if got := f.Body(); got != one.want {
				t.Errorf("body\n want %q\n  got %q", one.want, got)
			}
		})
	}
}

// The same holds for a section standing last.
func TestRemovingTheLastSectionAtTheTopOfTheBody(t *testing.T) {
	for name, one := range map[string]struct{ raw, want string }{
		"the only section": {"# Fur\n", ""},
		"one character up": {"x\n\n# Fur\n", "x\n"},
	} {
		t.Run(name, func(t *testing.T) {
			f := format.OpenDeckBody(one.raw)
			if err := f.RemoveSection(0); err != nil {
				t.Fatalf("remove: %v", err)
			}
			if got := f.Body(); got != one.want {
				t.Errorf("body\n want %q\n  got %q", one.want, got)
			}
		})
	}
}

// A section removed from a file written with carriage returns takes the blank
// line under its heading with it.
func TestRemoveSectionOfACrlfDeck(t *testing.T) {
	raw := strings.ReplaceAll(deck, "\n", "\r\n")
	f, err := format.OpenDeck([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.RemoveSection(0); err != nil {
		t.Fatalf("remove: %v", err)
	}
	want := strings.Replace(raw, "# The ones with fur\r\n\r\n", "", 1)
	if got := string(f.Bytes()); got != want {
		t.Errorf("section removed wrong\n want %q\n  got %q", want, got)
	}
}

// A card that already names a card model has the name replaced at its current position.
func TestSetCardModelOnACardThatNamedOne(t *testing.T) {
	f, err := format.OpenDeck([]byte(deck))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := f.SetCardModel(llama, "Beast"); err != nil {
		t.Fatalf("set the card model: %v", err)
	}
	want := strings.Replace(deck, "[[Animal]]", "[[Beast]]", 1)
	if got := string(f.Bytes()); got != want {
		t.Errorf("card model set wrong\n want %q\n  got %q", want, got)
	}
}

// A card with no card id is not the card of the empty card id.
func TestAnEmptyMarkAddressesNoCard(t *testing.T) {
	raw := "## Bare\n\n### Name\n\nx\n\n## Llama ^aaaaaaaaaa\n\n### Name\n\ny\n"
	f := format.OpenDeckBody(raw)
	if err := f.SetValue("", "Name", "z"); !errors.Is(err, format.ErrNoSuchCard) {
		t.Errorf("err = %v, want ErrNoSuchCard", err)
	}
	if f.Body() != raw {
		t.Error("a card without a card id was written to")
	}
}

// A place before the first section or after the last is outside the deck.
func TestASectionOutsideTheDeckIsRefused(t *testing.T) {
	for _, item := range []int{-1, 1} {
		f := format.OpenDeckBody(deck)
		if err := f.RenameSection(item, "Nowhere"); !errors.Is(err, format.ErrNoSuchSection) {
			t.Errorf("rename %d = %v, want ErrNoSuchSection", item, err)
		}
		if err := f.RemoveSection(item); !errors.Is(err, format.ErrNoSuchSection) {
			t.Errorf("remove %d = %v, want ErrNoSuchSection", item, err)
		}
		if err := f.AddCardUnder(item, format.Card{Heading: "Camel"}); !errors.Is(err, format.ErrNoSuchSection) {
			t.Errorf("add under %d = %v, want ErrNoSuchSection", item, err)
		}
		if f.Body() != deck {
			t.Errorf("a section at %d that is not there was written to", item)
		}
	}
}

// A section whose heading ends the file is renamed without a break the file did
// not end with.
func TestRenamingTheLastSectionWhoseHeadingEndsTheFile(t *testing.T) {
	f := format.OpenDeckBody("# One\n\n## Llama ^aaaaaaaaaa\n\n# Last")
	if err := f.RenameSection(1, "Final"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if want := "# One\n\n## Llama ^aaaaaaaaaa\n\n# Final"; f.Body() != want {
		t.Errorf("body\n want %q\n  got %q", want, f.Body())
	}
}

// A card added to a section is written at the end of it: before the next
// section, or at the end of the deck when none follows.
func TestAddCardBelowASectionWritesAtItsEnd(t *testing.T) {
	raw := "# One\n\n## Llama ^aaaaaaaaaa\n\n# Two\n"
	card := format.Card{Heading: "Camel", CardID: cardIDB}

	first := format.OpenDeckBody(raw)
	if err := first.AddCardUnder(0, card); err != nil {
		t.Fatalf("add: %v", err)
	}
	if want := "# One\n\n## Llama ^aaaaaaaaaa\n\n## Camel ^bbbbbbbbbb\n\n# Two\n"; first.Body() != want {
		t.Errorf("body\n want %q\n  got %q", want, first.Body())
	}

	last := format.OpenDeckBody(raw)
	if err := last.AddCardUnder(1, card); err != nil {
		t.Fatalf("add: %v", err)
	}
	if want := raw + "\n## Camel ^bbbbbbbbbb\n"; last.Body() != want {
		t.Errorf("body\n want %q\n  got %q", want, last.Body())
	}
}

// A card standing under a section before the first or past the last fails.
func TestDeckBody_ErrorsOnSectionOutOfRange(t *testing.T) {
	for _, item := range []int{-2, 2} {
		_, err := format.BuildDeckBody(format.Deck{
			Sections: []format.Section{{Name: "One"}, {Name: "Two"}},
			Cards:    []format.Card{{Heading: "Llama", Section: item}},
		})
		if !errors.Is(err, format.ErrNoSuchSection) {
			t.Errorf("section %d: body = %v, want ErrNoSuchSection", item, err)
		}
	}
}

// What follows the last value is the deck's tail, and a deck of prose alone has
// none to take.
func TestDeckBodyEndsOnTheTailOfTheDeck(t *testing.T) {
	for name, one := range map[string]struct {
		deck format.Deck
		want string
	}{
		"prose alone": {format.Deck{Preamble: "Only prose"}, "Only prose\n"},
		"empty":       {format.Deck{}, ""},
		"cards alone": {
			format.Deck{
				Cards: []format.Card{{Heading: "Llama", CardID: cardIDA, Section: format.NoSection}},
				Tail:  "\n\nafter",
			},
			"## Llama ^aaaaaaaaaa\n\nafter",
		},
		"sections alone": {
			format.Deck{Sections: []format.Section{{Name: "One"}}, Tail: "\n\nafter"},
			"# One\n\nafter",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := format.BuildDeckBody(one.deck)
			if err != nil {
				t.Fatalf("body: %v", err)
			}
			if got != one.want {
				t.Errorf("body\n want %q\n  got %q", one.want, got)
			}
		})
	}
}

// Only the cards cut by the card model are renamed, whichever order they stand in,
// and a card whose link lands on another card model keeps its field.
func TestRenameFieldSkipsTheCardsOfOtherCardModels(t *testing.T) {
	raw := "## Compost ^zpqrstvwxy\n\n[[Term]]\n\n### Name\n\nx\n\n" +
		"## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n"
	f := format.OpenDeckBody(raw)
	n, err := f.RenameField(
		map[string]string{"Term": "Term.md", "Animal": "Animal.md"}, "Animal.md", "Name", "Title")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if n != 1 {
		t.Errorf("renamed = %d, want 1", n)
	}
	want := strings.Replace(raw, "### Name\n\nLlama", "### Title\n\nLlama", 1)
	if f.Body() != want {
		t.Errorf("body\n want %q\n  got %q", want, f.Body())
	}
}

// A field heading that ends the file is renamed without a break the file did
// not end with.
func TestRenameFieldOfAHeadingThatEndsTheFile(t *testing.T) {
	f := format.OpenDeckBody("## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name")
	n, err := f.RenameField(map[string]string{"Animal": "Animal.md"}, "Animal.md", "Name", "Title")
	if err != nil {
		t.Fatalf("rename: %v", err)
	}
	if want := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Title"; n != 1 || f.Body() != want {
		t.Errorf("renamed %d\n want %q\n  got %q", n, want, f.Body())
	}
}

// The file keeps the newline it ends with when the section standing last is
// given another name.
func TestRenamingTheLastSectionKeepsTheFinalNewline(t *testing.T) {
	const front = "---\n" +
		"id: 01J8F3K2M9QRSTVWXYZ012\n" +
		"type: deck\n" +
		"---\n" +
		"\n"
	tests := []struct {
		name string
		body string
	}{
		{
			name: "cards under the heading",
			body: "# The ones with fur\n" +
				"\n" +
				"## Llama ^k7m2xq9fzp\n" +
				"\n" +
				"Q: Hair?\n" +
				"A: Wool.\n",
		},
		{
			name: "heading on the last line",
			body: "# The ones with fur\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			raw := front + tt.body
			f, err := format.OpenDeck([]byte(raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			if err := f.RenameSection(0, "The furred ones"); err != nil {
				t.Fatalf("rename: %v", err)
			}
			want := strings.Replace(raw, "# The ones with fur\n", "# The furred ones\n", 1)
			if got := string(f.Bytes()); got != want {
				t.Errorf("rename changed more than the heading\n want %q\n  got %q", want, got)
			}
		})
	}
}
