package format

import (
	"bytes"
	"fmt"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// A line of hashes with no space after them is text, whatever its level.
func TestAHashRunWithNoSpaceIsNotAHeading(t *testing.T) {
	body := "##Llama ^k7m2xq9fzp\n[[Animal]]\n\n# Furry\n\n##Cow\n[[Animal]]\n"
	d := ReadDeck(domain.Note{Body: body})
	if len(d.Cards) != 0 {
		t.Errorf("cards = %+v, want none", d.Cards)
	}
	if len(d.Sections) != 1 || d.Sections[0].Name != "Furry" {
		t.Errorf("sections = %+v, want the one named Furry", d.Sections)
	}
	if want := "##Cow\n[[Animal]]"; d.Sections[0].Preamble != want {
		t.Errorf("preamble = %q, want %q", d.Sections[0].Preamble, want)
	}
}

// A wikilink standing on the first line under its card's heading is replaced
// in place, and the heading above it stays.
func TestSetCardModelReplacesALinkOnTheLineBelowTheHeading(t *testing.T) {
	raw := "# Furry\n\n## Llama ^k7m2xq9fzp\n[[Animal]]\n\n### Name\n\nLlama\n"
	f := OpenDeckBody(raw)
	if err := f.SetCardModel("k7m2xq9fzp", "Beast"); err != nil {
		t.Fatalf("set the card model: %v", err)
	}
	if want := strings.Replace(raw, "[[Animal]]", "[[Beast]]", 1); f.Body() != want {
		t.Errorf("body = %q, want %q", f.Body(), want)
	}
}

// A problem about a card names the card and no template.
func TestOnCardFilesAProblemAgainstOneCard(t *testing.T) {
	if NoPosition != -1 {
		t.Fatalf("NoPosition = %d, want -1", NoPosition)
	}
	got := BuildCardProblem(3, FaultDuplicateCardID, "detail")
	want := Problem{
		Fault: FaultDuplicateCardID, Card: 3, Template: NoPosition, Detail: "detail",
	}
	if got != want {
		t.Errorf("problem = %+v, want %+v", got, want)
	}
}

func TestSectionAndLinkHelpers(t *testing.T) {
	if got := splitSections(nil, SectionLevel, FieldLevel); len(got) != 0 {
		t.Fatalf("expected empty sections, got %+v", got)
	}
	if lvl, name, ok := parseHeading([]byte("##\tTabbed ###"), SectionLevel, FieldLevel); !ok || lvl != 2 || name != "Tabbed" {
		t.Fatalf("unexpected tabbed heading: %d %q %v", lvl, name, ok)
	}
	if lvl, name, ok := parseHeading([]byte("## ###"), SectionLevel, FieldLevel); !ok || lvl != 2 || name != "" {
		t.Fatalf("unexpected empty closed heading: %d %q %v", lvl, name, ok)
	}
	if _, _, ok := parseHeading([]byte("##a"), SectionLevel, FieldLevel); ok {
		t.Fatal("expected single-letter suffix without space not to be a heading")
	}
	if text, carried := ReadHeading(" ^k7m2xq9fzp"); text != "" || carried != "k7m2xq9fzp" {
		t.Fatalf("unexpected ReadHeading with leading space: %q %q", text, carried)
	}
	if line, next := readLine([]byte("no-newline\r"), 0, 11); string(line) != "no-newline" || next != 11 {
		t.Fatalf("unexpected lineAt: %q %d", string(line), next)
	}
	if from := findLineStart([]byte("first\nsecond"), 0, 12); from != 6 {
		t.Fatalf("expected lineFrom 6, got %d", from)
	}
	if target, leadFrom := readCardModelLink([]byte("prefix [[Animal]]\n\n"), 3, 19); target != "" || leadFrom != 3 {
		t.Fatalf("expected no link when preceded by text, got %q %d", target, leadFrom)
	}
	if target, leadFrom := readCardModelLink([]byte("   \n"), 2, 4); target != "" || leadFrom != 2 {
		t.Fatalf("expected empty link at offset 2, got %q %d", target, leadFrom)
	}
	if got := collapseToLine("\nsecond"); got != "" {
		t.Fatalf("expected empty first line, got %q", got)
	}
	if got := findLinks("![[embed]] [single] [[a ] b]] [[unclosed"); len(got) != 2 ||
		got[0][0] != 0 || got[0][1] != 10 || got[1][0] != 20 || got[1][1] != 29 {
		t.Fatalf("unexpected links: %v", got)
	}
	if got := findLinks("[[a[b]] [[[c]] [[]] [[outer [[inner]] end]] [[unclosed["); len(got) != 4 ||
		got[0][0] != 0 || got[0][1] != 7 || got[1][0] != 8 || got[1][1] != 14 ||
		got[2][0] != 15 || got[2][1] != 19 || got[3][0] != 20 || got[3][1] != 43 {
		t.Fatalf("unexpected nested/bracketed links: %v", got)
	}
	if got := findLinks("[[Animal]]"); len(got) != 1 || got[0][0] != 0 || got[0][1] != 10 {
		t.Fatalf("unexpected link of a whole line: %v", got)
	}
	if got := findLinks("plain["); len(got) != 0 {
		t.Fatalf("expected no links in plain[, got %v", got)
	}
}

func createDeckBody(numCards int, linesPerCard int) []byte {
	var b bytes.Buffer
	b.WriteString("---\ntype: deck\n---\n\nDeck description.\n\n")
	for i := range numCards {
		fmt.Fprintf(&b, "# Section %d\n\n", i/10)
		fmt.Fprintf(&b, "## Card %d ^card%06d\n\n", i, i)
		b.WriteString("[[Animal]]\n\n")
		b.WriteString("Card description and notes.\n\n")
		b.WriteString("### Front\n\n")
		b.WriteString("```python\ndef test():\n    return 42\n```\n\n")
		for l := range linesPerCard {
			fmt.Fprintf(&b, "Line of prose number %d with some text.\n", l)
		}
		b.WriteString("\n### Back\n\n")
		b.WriteString("Back of the card explanation.\n\n")
	}
	return b.Bytes()
}

func createProseDenseBody(numLines int) []byte {
	var b bytes.Buffer
	b.WriteString("# Document Title\n\n")
	for i := range numLines {
		switch {
		case i%50 == 0:
			fmt.Fprintf(&b, "## Heading %d\n\n", i)
		case i%20 == 0:
			b.WriteString("```go\nfunc hello() {\n    // fence line\n}\n```\n\n")
		default:
			fmt.Fprintf(&b, "This is line %d with some prose and general text content.\n", i)
		}
	}
	return b.Bytes()
}

func BenchmarkSections(b *testing.B) {
	small := createDeckBody(10, 2)
	large := createDeckBody(1000, 5)
	prose := createProseDenseBody(5000)

	b.Run("DeckSmall", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(small)))
		b.ResetTimer()
		for range b.N {
			_ = splitSections(small, SectionLevel, FieldLevel)
		}
	})

	b.Run("DeckLarge", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(large)))
		b.ResetTimer()
		for range b.N {
			_ = splitSections(large, SectionLevel, FieldLevel)
		}
	})

	b.Run("ProseDense", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(prose)))
		b.ResetTimer()
		for range b.N {
			_ = splitSections(prose, SectionLevel, FieldLevel)
		}
	})
}

func BenchmarkReadDeck(b *testing.B) {
	smallRaw := createDeckBody(10, 2)
	smallNote := domain.Note{FileStat: domain.FileStat{Path: "Deck.md"}, Body: string(smallRaw)}

	largeRaw := createDeckBody(1000, 5)
	largeNote := domain.Note{FileStat: domain.FileStat{Path: "Deck.md"}, Body: string(largeRaw)}

	b.Run("DeckSmall", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(smallRaw)))
		b.ResetTimer()
		for range b.N {
			_ = ReadDeck(smallNote)
		}
	})

	b.Run("DeckLarge", func(b *testing.B) {
		b.ReportAllocs()
		b.SetBytes(int64(len(largeRaw)))
		b.ResetTimer()
		for range b.N {
			_ = ReadDeck(largeNote)
		}
	})
}
