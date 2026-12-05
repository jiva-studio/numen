package format_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/markdown"
	"github.com/jiva-studio/numen/plugins/views-flashcards-studio/backend/domain/format"
)

const twoFieldCard = "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n\n1.8 m\n"

// A value set to nothing leaves its heading with the blank line a heading is
// followed by, and the fields after it keep their places.
func TestSetValueToNothingKeepsTheFieldsAfterIt(t *testing.T) {
	f := format.OpenDeckBody(twoFieldCard)
	if err := f.SetValue("k7m2xq9fzp", "Name", ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	want := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\n### Height\n\n1.8 m\n"
	if got := f.Body(); got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

func TestSetTheLastValueToNothingEndsTheFileOnItsHeading(t *testing.T) {
	f := format.OpenDeckBody(twoFieldCard)
	if err := f.SetValue("k7m2xq9fzp", "Height", ""); err != nil {
		t.Fatalf("set: %v", err)
	}
	want := "## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\n\n### Height\n"
	if got := f.Body(); got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

// A card written after text that does not end its line is separated from it by
// two line breaks.
func TestAddCardAfterTextWithoutALineBreak(t *testing.T) {
	f := format.OpenDeckBody("Notes on animals")
	if err := f.AddCard(format.Card{Heading: "Alpaca"}); err != nil {
		t.Fatalf("add: %v", err)
	}
	want := "Notes on animals\n\n## Alpaca\n"
	if got := f.Body(); got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

// What a section's lead holds belongs to the section, so a deck that ends on
// that lead has only the break that ends the file.
func TestADeckEndingOnASectionLeadHasOnlyTheFinalBreakAsTail(t *testing.T) {
	deck := format.ReadDeck(note(t, "# Pets\n\nSome lead.\n"))
	if len(deck.Sections) != 1 || deck.Sections[0].Preamble != "Some lead." {
		t.Fatalf("sections = %+v", deck.Sections)
	}
	if deck.Tail != "\n" {
		t.Errorf("tail = %q, want the final break", deck.Tail)
	}
}

// A line that closes no pair of brackets after a link that does is not a link,
// and the link before it still holds the cut off.
func TestProjectKeepsALinkWhenALaterPairIsNeverClosed(t *testing.T) {
	head := strings.Repeat("a", format.HeadingRunes-3)
	got := format.GetHeadingText(head + " [[xy]] [[never closed and more")
	if got != head {
		t.Errorf("project = %q, want %q", got, head)
	}
}

// A file that carries an identifier is left as it is, and one that carries none
// is given it.
func TestWriteIdentifier(t *testing.T) {
	t.Run("a file carrying none", func(t *testing.T) {
		f, err := format.OpenDeck([]byte("---\ntitle: Animals\n---\n" + twoFieldCard))
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		wrote, err := f.WriteIdentifier("abc123")
		if err != nil || !wrote {
			t.Fatalf("write = %v, %v, want true, nil", wrote, err)
		}
		doc, err := markdown.Open(f.Bytes())
		if err != nil {
			t.Fatalf("reopen: %v", err)
		}
		if id, ok := doc.Frontmatter().GetIdentifier(); !ok || id != "abc123" {
			t.Errorf("identifier = %q, %v", id, ok)
		}
	})

	t.Run("a file carrying one", func(t *testing.T) {
		raw := "---\nid: first\n---\n" + twoFieldCard
		f, err := format.OpenDeck([]byte(raw))
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		wrote, err := f.WriteIdentifier("second")
		if err != nil || wrote {
			t.Fatalf("write = %v, %v, want false, nil", wrote, err)
		}
		if got := string(f.Bytes()); got != raw {
			t.Errorf("file changed: %q", got)
		}
	})

	t.Run("a frontmatter that cannot be written", func(t *testing.T) {
		f, err := format.OpenDeck([]byte("---\n{title: Animals}\n---\n" + twoFieldCard))
		if err != nil {
			t.Fatalf("open: %v", err)
		}
		if _, err := f.WriteIdentifier("abc123"); !errors.Is(err, markdown.ErrInline) {
			t.Errorf("err = %v, want ErrInline", err)
		}
	})
}

// proseCardModel is the awkward fixture the round trip is tested against: an
// unrecognized key, prose above the first template and prose under a template's heading.
const proseCardModel = "---\n" +
	"id: 01J8F3K2M9QRSTVWXYZ012\n" +
	"type: card-model\n" +
	"mine: keep me verbatim\n" +
	"fields:\n" +
	"  - Name\n" +
	"  - Height\n" +
	"---\n" +
	"How I show these.\n" +
	"\n" +
	"## Recognize\n" +
	"\n" +
	"The one to start with.\n" +
	"\n" +
	"### Front\n" +
	"\n" +
	"{{Name}}\n" +
	"\n" +
	"### Back\n" +
	"\n" +
	"{{Height}}\n"

// A card model read and written back unchanged yields the same body. Any
// difference is an unrequested diff on every save.
func TestReadingACardModelAndWritingItBackChangesNothing(t *testing.T) {
	for name, raw := range map[string]string{
		"the card model": proseCardModel,
		"crlf":           strings.ReplaceAll(proseCardModel, "\n", "\r\n"),
		"no frontmatter": "Above them all.\n\n## Recognize\n\nThe one to start with.\n\n" +
			"### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n",
		"no trailing break": "---\ntype: card-model\n---\n## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}",
		"no trailing break under a template's heading": "---\ntype: card-model\n---\n" +
			"## Recognize",
		"no templates": "---\ntype: card-model\n---\n",
		"bom":          "\xef\xbb\xbf---\ntype: card-model\n---\n## Recognize\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n",
		"comments and order": "---\n# a note to myself\nzebra: 1\n\ntype: card-model\n---\n" +
			"## Recognize\n\n### Front\n\none\n\n\ntwo\n\n### Back\n\n{{Height}}\n",
		"a heading of another name": "---\ntype: card-model\n---\n" +
			"## Recognize\n\n### Front\n\n{{Name}}\n\n### Notes\n\nThe one to start with.\n\n" +
			"### Back\n\n{{Height}}\n\n### Afterwards\n\nAnd this.\n",
		"a side written twice": "---\ntype: card-model\n---\n" +
			"## Recognize\n\n### Front\n\n{{Name}}\n\n### Front\n\nthe second one\n\n### Back\n\n{{Height}}\n",
	} {
		t.Run(name, func(t *testing.T) {
			doc, err := markdown.Open([]byte(raw))
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			read := format.ReadCardModel(markdown.Parse(domain.FileStat{Path: "Animal.md"}, []byte(raw)))
			body, err := format.BuildCardModelBody(read.Preamble, read.Templates, read.Tail)
			if err != nil {
				t.Fatalf("card model body: %v", err)
			}
			if want := markdown.Normalize(doc.Body()); body != want {
				t.Errorf("the round trip changed the card model\n want %q\n  got %q", want, body)
			}
		})
	}
}

// vault is the directory of fixtures that can be opened in the application.
const vault = "testdata/cards"

// Every deck and card model of the fixture vault, read and written back, yields
// the same body. The fixtures are awkward on purpose, and a save that changes
// nothing must produce no change.
func TestReadingTheFixtureVaultAndWritingItBackChangesNothing(t *testing.T) {
	entries, err := os.ReadDir(vault)
	if err != nil {
		t.Fatalf("read the vault: %v", err)
	}
	for _, entry := range entries {
		t.Run(entry.Name(), func(t *testing.T) {
			path := filepath.Join(vault, entry.Name())
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}
			doc, err := markdown.Open(raw)
			if err != nil {
				t.Fatalf("open: %v", err)
			}
			n := markdown.Parse(domain.FileStat{Path: path}, raw)

			var body string
			switch n.Type {
			case format.TypeDeck:
				body, err = format.BuildDeckBody(format.ReadDeck(n))
			case format.TypeCardModel:
				read := format.ReadCardModel(n)
				body, err = format.BuildCardModelBody(read.Preamble, read.Templates, read.Tail)
			default:
				t.Fatalf("type = %q, want a deck or a card model", n.Type)
			}
			if err != nil {
				t.Fatalf("body: %v", err)
			}
			if want := markdown.Normalize(doc.Body()); body != want {
				t.Errorf("the round trip changed the file\n want %q\n  got %q", want, body)
			}
		})
	}
}

// A write to one template changes nothing else: the prose above the first
// template and the prose under every other template's heading keep their bytes.
func TestWritingOneTemplatePreservesTheRestOfTheCardModelAlone(t *testing.T) {
	raw := "---\ntype: card-model\n---\n" +
		"How I show these.\n\n" +
		"## Recognize\n\nThe one to start with.\n\n### Front\n\n{{Name}}\n\n### Back\n\n{{Height}}\n\n" +
		"## Name it\n\nAnd this one the other way round.\n\n### Front\n\n{{Height}}\n\n### Back\n\n{{Name}}\n"

	read := format.ReadCardModel(markdown.Parse(domain.FileStat{Path: "Animal.md"}, []byte(raw)))
	target := append([]format.CardTemplate(nil), read.Templates...)
	target[0].Back = "**{{Height}}**"

	body, err := format.BuildCardModelBody(read.Preamble, target, read.Tail)
	if err != nil {
		t.Fatalf("card model body: %v", err)
	}

	doc, err := markdown.Open([]byte(raw))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	want := strings.Replace(markdown.Normalize(doc.Body()), "{{Height}}\n\n## Name it",
		"**{{Height}}**\n\n## Name it", 1)
	if body != want {
		t.Errorf("the write reached further than the template\n want %q\n  got %q", want, body)
	}
}

// A card model shows a card once through each template it carries, and a template is not
// addressed by its name here. Two templates of one name are two templates, and what
// each holds is in the file.
func TestACardModelKeepsEveryTemplateItIsGiven(t *testing.T) {
	body, err := format.BuildCardModelBody("", []format.CardTemplate{
		{Name: "Recognize", Front: "{{Name}}", Back: "{{Height}}"},
		{Name: "Recognize", Front: "{{Height}}", Back: "{{Name}}"},
	}, "")
	if err != nil {
		t.Fatalf("card model body: %v", err)
	}

	read := format.ReadCardModel(domain.Note{Body: body})
	if len(read.Templates) != 2 {
		t.Fatalf("templates = %+v, want both of them", read.Templates)
	}
	if read.Templates[0].Front != "{{Name}}" || read.Templates[0].Back != "{{Height}}" {
		t.Errorf("the first template = %+v", read.Templates[0])
	}
	if read.Templates[1].Front != "{{Height}}" || read.Templates[1].Back != "{{Name}}" {
		t.Errorf("the second template = %+v", read.Templates[1])
	}
}

func wholeAnimals() map[string]format.CardModel {
	return map[string]format.CardModel{"Animal": {Fields: []string{"Name"}}}
}

func createWholeID() format.ID { return "zpqrstvwxy" }

// A heading that has fallen out of step with the card's first field is written
// again from the first line of that field, with the card id the card carries.
func TestWholeWritesTheHeadingFromTheFirstField(t *testing.T) {
	body := "\n## Old ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\nthe woolly one\n"

	got, provided := format.AssignCardIDs(body, wholeAnimals(), createWholeID)

	want := "\n## Llama ^k7m2xq9fzp\n\n[[Animal]]\n\n### Name\n\nLlama\nthe woolly one\n"
	if got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
	if len(provided) != 0 {
		t.Errorf("given = %+v, want no card id given", provided)
	}
}

// A card of an undeclared card model keeps its heading and is still assigned
// its card id.
func TestWholeKeepsTheHeadingOfACardWhoseCardModelIsUnknown(t *testing.T) {
	body := "\n## Old\n\n[[Plant]]\n\n### Name\n\nFern\n"

	got, _ := format.AssignCardIDs(body, wholeAnimals(), createWholeID)

	want := "\n## Old ^zpqrstvwxy\n\n[[Plant]]\n\n### Name\n\nFern\n"
	if got != want {
		t.Errorf("body\n want %q\n  got %q", want, got)
	}
}

// A heading that already matches is not written again: the spacing around it is
// preserved as authored.
func TestWholePreservesAHeadingInStepAsItExists(t *testing.T) {
	body := "\n##   Llama ^k7m2xq9fzp  \n\n[[Animal]]\n\n### Name\n\nLlama\n"

	got, provided := format.AssignCardIDs(body, wholeAnimals(), createWholeID)

	if got != body {
		t.Errorf("body\n want %q\n  got %q", body, got)
	}
	if len(provided) != 0 {
		t.Errorf("given = %+v", provided)
	}
}

// A heading that ends the body is written without a line break after it.
func TestWholeWritesTheLastHeadingWithoutAnEnding(t *testing.T) {
	got, provided := format.AssignCardIDs("## Llama", nil, createWholeID)

	if want := "## Llama ^zpqrstvwxy"; got != want {
		t.Errorf("body = %q, want %q", got, want)
	}
	if len(provided) != 1 {
		t.Errorf("given = %+v", provided)
	}
}

// A template added with only its front typed is a heading and a Front side, and no
// Back side is written for the empty half.
func TestCardModelBodyHasAHeadingAndAFrontSideForATemplateWithOnlyAFront(t *testing.T) {
	body, err := format.BuildCardModelBody("", []format.CardTemplate{
		{Name: "Card 1", Front: "What lives under {{Field 1}}?"},
	}, "")
	if err != nil {
		t.Fatalf("card model body: %v", err)
	}

	want := "## Card 1\n\n### Front\n\nWhat lives under {{Field 1}}?"
	if body != want {
		t.Errorf("body = %q, want %q", body, want)
	}
}
