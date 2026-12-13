package format_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

func note(t *testing.T, raw string) domain.Note {
	t.Helper()
	return markdown.Parse(domain.FileStat{Path: "Animals.md", Size: int64(len(raw))}, []byte(raw))
}

func getProblem(t *testing.T, problems []format.Problem, fault format.Fault) format.Problem {
	t.Helper()
	var found []format.Problem
	for _, p := range problems {
		if p.Fault == fault {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		t.Fatalf("problems of %q = %d, want one\n%+v", fault, len(found), problems)
	}
	if found[0].Detail == "" {
		t.Errorf("the problem says nothing to the person: %+v", found[0])
	}
	return found[0]
}

func cardHeadings(deck format.Deck) []string {
	var out []string
	for _, c := range deck.Cards {
		out = append(out, c.Heading)
	}
	return out
}

func fieldsOf(card format.Card) []string {
	var out []string
	for _, v := range card.Values {
		out = append(out, v.Field)
	}
	return out
}

func TestADeckIsReadCardByCard(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

Cards I am learning.

## Llama

[[Animal]]

### Height

about 45" (shoulder)

### Life span

about 20 years

## компост

[[Термин]]

### Значение

перегной из листьев и травы
`))

	if deck.Preamble != "\nCards I am learning.\n\n" {
		t.Errorf("preamble = %q", deck.Preamble)
	}
	if got := cardHeadings(deck); !slices.Equal(got, []string{"Llama", "компост"}) {
		t.Fatalf("cards = %v", got)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %v", deck.Problems)
	}

	llama := deck.Cards[0]
	if llama.CardModelLink != "Animal" {
		t.Errorf("card model = %q", llama.CardModelLink)
	}
	if got := fieldsOf(llama); !slices.Equal(got, []string{"Height", "Life span"}) {
		t.Errorf("fields = %v", got)
	}
	if got, _ := llama.Value("Height"); got != `about 45" (shoulder)` {
		t.Errorf("Height = %q", got)
	}
	// A name that is not Latin is a name.
	if got, _ := deck.Cards[1].Value("Значение"); got != "перегной из листьев и травы" {
		t.Errorf("Значение = %q", got)
	}
	if deck.Cards[1].CardModelLink != "Термин" {
		t.Errorf("card model = %q", deck.Cards[1].CardModelLink)
	}
}

// Two first fields that begin alike are two cards of one heading. Their card ids
// tell them apart, and nothing else needed them to differ.
func TestTwoCardsOfOneHeading(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## Llama ^k7m2xq9fzp

[[Animal]]

### Height

about 45"

## Llama ^zpqrstvwxy

[[Animal]]

### Height

about 46"
`))

	if got := cardHeadings(deck); !slices.Equal(got, []string{"Llama", "Llama"}) {
		t.Fatalf("cards = %v, both are read", got)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %+v, want two cards of one heading to be two cards", deck.Problems)
	}
	got, err := deck.FindCard("zpqrstvwxy")
	if err != nil {
		t.Fatalf("the second card is not addressed by its card id: %v", err)
	}
	if target, _ := got.Value("Height"); target != `about 46"` {
		t.Errorf("the card id reached the wrong card: %q", target)
	}
}

// A card copied manually carries the card id it was copied from. Both are read and
// both are displayed with a mark: no user content disappears from the screen, and
// which of the two is meant cannot be determined by the application.
func TestTwoCardsOfOneMark(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## Llama ^k7m2xq9fzp

[[Animal]]

### Height

about 45"

## Alpaca ^k7m2xq9fzp

[[Animal]]

### Height

about 35"

## Vicuña ^zpqrstvwxy

[[Animal]]

### Height

about 30"
`))

	var against []int
	for _, p := range deck.Problems {
		if p.Fault == format.FaultDuplicateCardID {
			against = append(against, p.Card)
		}
	}
	if !slices.Equal(against, []int{0, 1}) {
		t.Errorf("problems = %+v, want one against each of the two", deck.Problems)
	}
	if got := cardHeadings(deck); !slices.Equal(got, []string{"Llama", "Alpaca", "Vicuña"}) {
		t.Errorf("cards = %v, want all of them read", got)
	}
	if got, _ := deck.Cards[1].Value("Height"); got != `about 35"` {
		t.Errorf("the second of the two was not read whole: %q", got)
	}
}

// of them, so a name ending in one keeps it and is the whole of what the card
// is called.
func TestAHeadingEndingInAHash(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## C#

[[Language]]

### F#

1999

## C ###

[[Language]]

### Height

1972
`))

	if got := cardHeadings(deck); !slices.Equal(got, []string{"C#", "C"}) {
		t.Fatalf("cards = %v", got)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %v, want two cards of two names", deck.Problems)
	}
	if got := fieldsOf(deck.Cards[0]); !slices.Equal(got, []string{"F#"}) {
		t.Errorf("fields = %v", got)
	}
}

func TestTwoFieldsOfOneName(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## Llama

[[Animal]]

### Height

about 45"

### Height

about 46"
`))

	card := deck.Cards[0]
	if got := getProblem(t, deck.Problems, format.FaultTwoValues); got.Card != 0 || got.Field != "Height" {
		t.Errorf("problem = %+v, want it against the first card and its Height", got)
	}
	if got, ok := card.Value("Height"); !ok || got != `about 45"` {
		t.Errorf("Height = %q, want the first", got)
	}
	if len(card.Values) != 2 {
		t.Errorf("values = %v, both are kept", card.Values)
	}
}

// A card whose first paragraph is not a lone wikilink names no card model. Its
// values are read either way.
func TestACardNamesNoCardModel(t *testing.T) {
	for name, head := range map[string]string{
		"prose":                      "A llama is an animal.",
		"a link in prose":            "[[Animal]] is what it is.",
		"two links":                  "[[Animal]] [[Mammal]]",
		"a link under prose":         "About this one.\n\n[[Animal]]",
		"a link with prose under it": "[[Animal]]\nand a second line",
		"nothing at all":             "",
	} {
		t.Run(name, func(t *testing.T) {
			deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n## Llama\n\n"+head+"\n\n### Height\n\nabout 45\"\n"))

			card := deck.Cards[0]
			if card.CardModelLink != "" {
				t.Errorf("card model = %q, want none", card.CardModelLink)
			}
			if got := getProblem(t, deck.Problems, format.FaultNoCardModel).Card; got != 0 {
				t.Errorf("card = %d", got)
			}
			if got, ok := card.Value("Height"); !ok || got != `about 45"` {
				t.Errorf("the value was not read: %q", got)
			}
			if head != "" && !strings.Contains(card.Preamble, strings.SplitN(head, "\n", 2)[0]) {
				t.Errorf("lead = %q, want content under heading", card.Preamble)
			}
		})
	}
}

func TestALinkWithProseUnderItAtTheEndOfTheFileNamesNoCardModel(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n## Llama\n\n[[Animal]]\nand a second line"))

	if got := deck.Cards[0].CardModelLink; got != "" {
		t.Errorf("card model = %q, want none", got)
	}
	getProblem(t, deck.Problems, format.FaultNoCardModel)
}

func TestALoneWikilinkIsTheCardModelAndTheRestIsLead(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## Llama

[[Animal]]

Written on the seed packet.

### Height

about 45"
`))

	card := deck.Cards[0]
	if card.CardModelLink != "Animal" {
		t.Errorf("card model = %q", card.CardModelLink)
	}
	if card.Preamble != "Written on the seed packet." {
		t.Errorf("lead = %q", card.Preamble)
	}
}

// A first field that is empty gives a heading of nothing, and the card is a
// card like any other.
func TestACardWithNothingInItsHeading(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n## \n\n[[Animal]]\n\n### Height\n\nabout 45\"\n"))

	if len(deck.Cards) != 1 {
		t.Fatalf("cards = %v, a heading of nothing still opens a card", deck.Cards)
	}
	if deck.Cards[0].Heading != "" {
		t.Errorf("heading = %q", deck.Cards[0].Heading)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %+v, want a heading of nothing to be no fault", deck.Problems)
	}
	if got, _ := deck.Cards[0].Value("Height"); got != `about 45"` {
		t.Errorf("the value was not read: %q", got)
	}
}

// A first-level heading opens a section. The cards under it belong to it until the
// next one, and the section is a name plus the user's own text.
func TestAFirstLevelHeadingOpensASection(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

Cards I am learning.

## Loose ^k7m2xq9fzp

[[Animal]]

### Height

about 45"

# Roots

The ones I began with.

## Compost ^zpqrstvwxy

[[Term]]

### Значение

перегной

# Roots

## Bracken ^m9n8b7v6c5

[[Term]]

### Значение

папоротник

# Empty
`))

	if deck.Preamble != "\nCards I am learning.\n\n" {
		t.Errorf("preamble = %q, want what is above the first of them", deck.Preamble)
	}
	// Two sections may carry one name, and an empty section is kept.
	var target []string
	for _, s := range deck.Sections {
		target = append(target, s.Name)
	}
	if !slices.Equal(target, []string{"Roots", "Roots", "Empty"}) {
		t.Fatalf("sections = %v", target)
	}
	// Text between a section's heading and its first card is the section's.
	if deck.Sections[0].Preamble != "The ones I began with." {
		t.Errorf("lead = %q", deck.Sections[0].Preamble)
	}
	if deck.Sections[1].Preamble != "" || deck.Sections[2].Preamble != "" {
		t.Errorf("sections = %+v, want no text under either", deck.Sections[1:])
	}

	// A card may stand before the first section, and is placed under none.
	var sections []int
	for _, c := range deck.Cards {
		sections = append(sections, c.Section)
	}
	if !slices.Equal(sections, []int{format.NoSection, 0, 1}) {
		t.Errorf("sections = %v, want the first card under none", sections)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %+v", deck.Problems)
	}
}

// A deck of sections and no cards is still sections, and the text written under
// each of them is kept.
func TestADeckOfSectionsAndNoCards(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n# Animals\n\n### Not a card\n\nprose.\n"))

	if len(deck.Cards) != 0 {
		t.Fatalf("cards = %v", deck.Cards)
	}
	if deck.Preamble != "\n" {
		t.Errorf("preamble = %q, want what is above the first section", deck.Preamble)
	}
	if len(deck.Sections) != 1 || deck.Sections[0].Name != "Animals" {
		t.Fatalf("sections = %+v", deck.Sections)
	}
	// A heading nothing reads is text under the section it falls in.
	if deck.Sections[0].Preamble != "### Not a card\n\nprose." {
		t.Errorf("lead = %q", deck.Sections[0].Preamble)
	}
}

// The format spends two heading levels and no more, so a heading below them is
func TestAValueContainsADeeperHeading(t *testing.T) {
	deck := format.ReadDeck(note(t, `---
type: deck
---

## Llama

[[Animal]]

### Height

#### At the shoulder

about 45"

##### Standing

about 5' 6"

### Life span

about 20 years
`))

	card := deck.Cards[0]
	if got := fieldsOf(card); !slices.Equal(got, []string{"Height", "Life span"}) {
		t.Fatalf("fields = %v", got)
	}
	height, _ := card.Value("Height")
	for _, want := range []string{"#### At the shoulder", "##### Standing", `about 5' 6"`} {
		if !strings.Contains(height, want) {
			t.Errorf("Height = %q, want it to hold %q", height, want)
		}
	}
}

// A heading inside a code fence is an example of a heading.
func TestAFencedHeadingOpensNothing(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n## Llama\n\n[[Animal]]\n\n### Height\n\n```markdown\n## Alpaca\n\n### Weight\n```\n"))

	if got := cardHeadings(deck); !slices.Equal(got, []string{"Llama"}) {
		t.Errorf("cards = %v", got)
	}
	if got := fieldsOf(deck.Cards[0]); !slices.Equal(got, []string{"Height"}) {
		t.Errorf("fields = %v", got)
	}
}

// A block opened with tildes is closed by tildes, so the backticks inside it
// are part of the example and a heading standing among them opens nothing.
func TestATildeFencedExampleContainsBackticks(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n"+
		"## Llama\n\n[[Animal]]\n\n### Height\n\n"+
		"~~~markdown\n```\n## Alpaca\n```\n### Weight\n~~~\n\n"+
		"## Vicuña\n\n[[Animal]]\n\n### Height\n\nabout 36\"\n"))

	if got := cardHeadings(deck); !slices.Equal(got, []string{"Llama", "Vicuña"}) {
		t.Errorf("cards = %v", got)
	}
	if got := fieldsOf(deck.Cards[0]); !slices.Equal(got, []string{"Height"}) {
		t.Errorf("fields = %v", got)
	}
	if !strings.Contains(deck.Cards[0].Values[0].Text, "## Alpaca") {
		t.Errorf("the example was cut out of the value: %q", deck.Cards[0].Values[0].Text)
	}
}

func TestAnEmptyDeck(t *testing.T) {
	n := note(t, "---\ntype: deck\n---\n\nNothing here yet.\n")
	if n.Type != format.TypeDeck {
		t.Fatalf("type = %q", n.Type)
	}

	deck := format.ReadDeck(n)
	if len(deck.Cards) != 0 {
		t.Errorf("cards = %v", deck.Cards)
	}
	if len(deck.Problems) != 0 {
		t.Errorf("problems = %v", deck.Problems)
	}
	if deck.Preamble != "\nNothing here yet.\n" {
		t.Errorf("preamble = %q", deck.Preamble)
	}
}

// A value ends where its own text ends, so what a file ends with after the last
// value is the tail and belongs to no value. The preamble is the bytes above the
// first card, down to the line its heading opens on.
func TestThePreambleAndTheTail(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\nCards I am learning.\n\n"+
		"## Llama\n\n[[Animal]]\n\n### Height\n\nabout 45\"\n\n\n"))

	if deck.Preamble != "\nCards I am learning.\n\n" {
		t.Errorf("preamble = %q", deck.Preamble)
	}
	if got, _ := deck.Cards[0].Value("Height"); got != `about 45"` {
		t.Errorf("Height = %q, want the blank lines under it left out of it", got)
	}
	if deck.Tail != "\n\n\n" {
		t.Errorf("tail = %q, want what the file ends with", deck.Tail)
	}
}

// A deck of no cards is all preamble, and there is nothing for a tail to
// follow.
func TestADeckOfNoCardsIsAllPreamble(t *testing.T) {
	deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\nAnimals\n\n### Not a card\n\nprose.\n"))

	if len(deck.Cards) != 0 {
		t.Fatalf("cards = %v", deck.Cards)
	}
	if deck.Preamble != "\nAnimals\n\n### Not a card\n\nprose.\n" {
		t.Errorf("preamble = %q", deck.Preamble)
	}
	if deck.Tail != "" {
		t.Errorf("tail = %q", deck.Tail)
	}
}

// The tail follows the last thing that was read, whatever that was.
func TestTheTailOfACardThatHasNothingBelowIt(t *testing.T) {
	for name, want := range map[string]string{
		"## Llama\n\n[[Animal]]\n\n":               "\n\n",
		"## Llama\n\n[[Animal]]\n\nA lead.\n\n":    "\n\n",
		"## Llama\n\n":                             "\n\n",
		"## Llama\n\n[[Animal]]\n\n### Height\n\n": "\n\n",
	} {
		t.Run(name, func(t *testing.T) {
			deck := format.ReadDeck(note(t, "---\ntype: deck\n---\n\n"+name))
			if deck.Tail != want {
				t.Errorf("tail = %q, want %q", deck.Tail, want)
			}
		})
	}
}

func TestADeckOfCRLFReadsAsOneKindOfBreak(t *testing.T) {
	raw := "---\r\ntype: deck\r\n---\r\n\r\n## Llama\r\n\r\n[[Animal]]\r\n\r\n### Height\r\n\r\nabout 45\"\r\nat the shoulder\r\n"
	deck := format.ReadDeck(note(t, raw))

	if deck.Cards[0].CardModelLink != "Animal" {
		t.Errorf("card model = %q", deck.Cards[0].CardModelLink)
	}
	if got, _ := deck.Cards[0].Value("Height"); got != "about 45\"\nat the shoulder" {
		t.Errorf("Height = %q, want no carriage returns", got)
	}
}
