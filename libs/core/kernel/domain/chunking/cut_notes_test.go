package chunking

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestNotesKeepCJKPunctuationAndSkipBlankText(t *testing.T) {
	const paragraph = "这是一个测试。这是另一个句子，用于验证全角标点！这样的文本真的可以通过吗？「当然可以」『没问题』、很好〜"
	notes := []domain.Note{
		{Body: paragraph, FileStat: domain.FileStat{Size: int64(len(paragraph))}},
		{Body: " \t\n\u3000", Title: " "},
	}
	got := (CutNotes{}).Execute(notes)
	if chunks := got[0].Chunks; len(chunks) != 1 || len(chunks[0].Small) != 1 || chunks[0].Small[0].Text != paragraph {
		t.Errorf("CJK chunks = %+v", chunks)
	}
	if len(got[1].Chunks) != 0 {
		t.Errorf("a blank note produced %+v", got[1].Chunks)
	}
}

func TestNoteTitleAndBodyOffsets(t *testing.T) {
	notes := []domain.Note{
		{Title: "River", Body: "stream", FileStat: domain.FileStat{Size: 6}},
		{Title: "Lake", Body: "   ", FileStat: domain.FileStat{Size: 7}},
	}
	got := (CutNotes{}).Execute(notes)
	if chunks := got[0].Chunks; len(chunks) != 1 || chunks[0].Start != 0 || chunks[0].Text != "River\nstream" || len(chunks[0].Small) != 1 || chunks[0].Small[0].Text != "stream" {
		t.Errorf("body chunks = %+v, want title only in the large chunk", chunks)
	}
	if chunks := got[1].Chunks; len(chunks) != 1 || chunks[0].Start != 4 || chunks[0].Length != 3 || chunks[0].Text != "Lake" {
		t.Errorf("blank body chunks = %+v, want title at byte 4", chunks)
	}
}

func TestHeadingIDsUseOnlyASCIIAlphanumericsAndHyphens(t *testing.T) {
	var note domain.Note
	var want []string
	for _, word := range []string{"0", "9", "a", "z", "A", "Z", "-", "a-Z9"} {
		note.Headings = append(note.Headings, domain.Heading{Level: 2, Text: "River ^" + word})
		want = append(want, "River")
	}
	for _, heading := range []string{"River ^a_b", "River ^é", "River ^", "River plain", "River tag^abc"} {
		note.Headings = append(note.Headings, domain.Heading{Level: 2, Text: heading})
		want = append(want, heading)
	}
	note.Headings = append(note.Headings, domain.Heading{Level: 2, Text: "^abc"}, domain.Heading{Level: 2, Text: " ^abc"}, domain.Heading{Level: 1, Text: "Intro ^0"})
	want = append(want, "Intro ^0")
	headings := getIndexedHeadings(note, domain.NoteProfile{IDHeadingLevels: []int{2}})
	var got []string
	for _, heading := range headings {
		got = append(got, heading.Text)
	}
	if !slices.Equal(got, want) {
		t.Errorf("headings = %q, want %q", got, want)
	}
	headings = getIndexedHeadings(note, domain.NoteProfile{HeadingLevels: []int{1}})
	if len(headings) != 1 || headings[0].Text != "Intro ^0" {
		t.Errorf("level one = %+v, want Intro ^0", headings)
	}
}

func TestVersionHeadingsOnlyOnLargeChunks(t *testing.T) {
	doc := domain.NewVersionText(domain.TextVersion{}, []domain.TextSegment{{Heading: "Intro", Text: "first "}, {Heading: "Next", Text: "second"}})
	chunks := CutVersion(doc, Sizes{}, Legibility{})
	if len(chunks) != 2 {
		t.Fatalf("chunks = %+v, want two sections", chunks)
	}
	for i, title := range []string{"Intro", "Next"} {
		if !slices.Equal(chunks[i].Opens, []string{title}) || len(chunks[i].Small) != 1 || len(chunks[i].Small[0].Opens) != 0 {
			t.Errorf("section %q = %+v, want its heading only on the large chunk", title, chunks[i])
		}
	}
}

func TestNoteRecipeDiffersBetweenChunkSizes(t *testing.T) {
	small, large := NewCutNotes(256).Recipe(), NewCutNotes(512).Recipe()
	if small == large {
		t.Errorf("a cut at 256 tokens and one at 512 tokens share the recipe %q", small)
	}
}

func TestNoteRecipeIsTheSameForEqualChunkSizes(t *testing.T) {
	first, second := NewCutNotes(512).Recipe(), NewCutNotes(512).Recipe()
	if first == "" || first != second {
		t.Errorf("two cuts at 512 tokens have the recipes %q and %q, want one non-empty recipe", first, second)
	}
}

func TestNoteRecipeNamesTheCharacterLimit(t *testing.T) {
	if got := NewCutNotes(512).Recipe(); !strings.Contains(got, "limit=1024") {
		t.Errorf("recipe %q of a cut at 512 tokens does not name the limit of 1024 characters", got)
	}
}

func TestNoteRecipeWithNoSizeNamesTheDefaultLimit(t *testing.T) {
	if got := NewCutNotes(0).Recipe(); !strings.Contains(got, "limit=1000") {
		t.Errorf("recipe %q of a cut with no size does not name the default limit of 1000 characters", got)
	}
}

func TestNoteRecipeIgnoresLegibility(t *testing.T) {
	strict := NewCutNotes(512)
	strict.Legibility = Legibility{Alphabetic: 0.9}
	if strict.Recipe() == "" || strict.Recipe() != NewCutNotes(512).Recipe() {
		t.Errorf("a stricter legibility changed the recipe: %q", strict.Recipe())
	}
}

func TestExecuteStampsEveryNoteWithTheRecipe(t *testing.T) {
	notes := []domain.Note{
		{Title: "Hedge", Body: line(40), FileStat: domain.FileStat{Size: int64(len(line(40)))}},
		{Title: "Gate", Body: line(5), FileStat: domain.FileStat{Size: int64(len(line(5)))}},
	}
	for _, tokens := range []int{256, 512} {
		splitter := NewCutNotes(tokens)
		for _, got := range splitter.Execute(notes) {
			if got.Recipe == "" || got.Recipe != splitter.Recipe() {
				t.Errorf("note %q cut at %d tokens has the recipe %q, want %q", got.Note.Title, tokens, got.Recipe, splitter.Recipe())
			}
		}
	}
}

// A note is cut at the sizes given, and the chunk that carries a vector stays
// under the limit. A chunk over the model's input limit is embedded truncated,
// and then it indexes text it does not hold.
func TestASmallChunkIsSplitBelowTheLimitGiven(t *testing.T) {
	body := strings.TrimSpace(strings.Repeat("chunks carry vectors ", 200))
	n := domain.Note{
		FileStat: domain.FileStat{Path: "notes/cut.md", Size: int64(len(body)), ModTime: time.Unix(0, 1)},
		Title:    "Cut",
		Body:     body,
	}

	for _, limit := range []int{64, 512} {
		cutResult := CutNotes{Sizes: Sizes{Limit: limit}}.Execute([]domain.Note{n})
		chunks := cutResult[0].Chunks
		if len(chunks) != 1 {
			t.Fatalf("a note is one large chunk, and it was cut into %d", len(chunks))
		}
		if chunks[0].Length != len(body) {
			t.Errorf("the large chunk holds %d bytes of a note of %d", chunks[0].Length, len(body))
		}
		if len(chunks[0].Small) == 0 {
			t.Fatalf("nothing inside the note carries a vector at a limit of %d", limit)
		}
		for _, small := range chunks[0].Small {
			if target := utf8.RuneCountInString(small.Text); target > limit {
				t.Errorf("a chunk holds %d characters, instructed to hold %d", target, limit)
			}
		}
	}
}

// A type declared by a plugin is chunked as its profile specifies: here only the headings of two levels, the
// second without the block id it ends in, and no chunks; a type with no headings produces none.
func TestANoteOfADeclaredTypeIsCachedAsItsProfileReturns(t *testing.T) {
	profiles := map[domain.NoteType]domain.NoteProfile{
		"sheet": {HasChunks: true, HeadingLevels: []int{1, 2}, IDHeadingLevels: []int{2}},
		"bare":  {HeadingLevels: []int{}},
	}
	cuts := CutNotes{FindProfile: func(t domain.NoteType) (domain.NoteProfile, bool) {
		profile, declared := profiles[t]
		return profile, declared
	}}
	sheet := domain.Note{
		Type: "sheet", Title: "Sheet", Body: "# Part\n## Q ^k7m2xq9fzp\n",
		Headings: []domain.Heading{{Level: 1, Text: "Part"}, {Level: 2, Text: "Q ^k7m2xq9fzp"}, {Level: 2, Text: "^zzzz"}, {Level: 3, Text: "Detail"}},
	}
	bareNote := domain.Note{Type: "bare", Title: "B", Headings: []domain.Heading{{Level: 1, Text: "Face"}}}
	ordinary := domain.Note{Type: domain.TypeNote, Title: "O", Body: "# One\n", Headings: []domain.Heading{{Level: 1, Text: "One ^kept"}}}

	cutResult := cuts.Execute([]domain.Note{sheet, bareNote, ordinary})

	if len(cutResult[0].Chunks) == 0 {
		t.Errorf("a profile that says nothing of chunks has the note cut: %+v", cutResult[0])
	}
	if got := cutResult[0].Headings; len(got) != 2 || got[0].Text != "Part" || got[1].Text != "Q" {
		t.Errorf("the sheet keeps both heading levels without the block id, got %+v", got)
	}
	if len(cutResult[1].Headings) != 0 {
		t.Errorf("a type with no headings keeps %+v", cutResult[1].Headings)
	}
	if got := cutResult[2].Headings; len(got) != 1 || got[0].Text != "One ^kept" {
		t.Errorf("an ordinary note keeps every heading as it is, got %+v", got)
	}
}

func TestANoteOfATypeWithNoChunksIsNotSplit(t *testing.T) {
	cuts := CutNotes{FindProfile: func(domain.NoteType) (domain.NoteProfile, bool) {
		return domain.NoteProfile{HasChunks: false}, true
	}}
	sample := domain.Note{Type: "sample", Title: "Sample", Body: "# Part\n"}

	cutResult := cuts.Execute([]domain.Note{sample})

	if len(cutResult[0].Chunks) != 0 {
		t.Errorf("a note whose type has no chunks was cut: %+v", cutResult[0].Chunks)
	}
}
