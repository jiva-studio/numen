package chunking

import (
	"slices"
	"sort"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func line(n int) string {
	rotation := []string{"hedge", "gate", "shed", "compost", "marrow"}
	out := make([]string, n)
	for i := range out {
		out[i] = rotation[i%len(rotation)]
	}
	return strings.Join(out, " ")
}

const (
	latin    = "The hedge is thick, tangled, overgrown and very old."
	cyrillic = "Забор старый, кривой, дырявый и очень длинный, но крепкий."
	sanskrit = "udyāna pathaḥ dvāram bījāni śākhāḥ jalaṁ kṣetram"
	noise    = "ει; ·, .· ;, ·. ;· ., ·· ;, .· ει ;· ., ·, .· ;,"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		name      string
		text      string
		parts     []domain.PartStart
		sizes     Sizes
		reads     Legibility
		wantLarge int
		wantSmall int
		locations []string
	}{
		{
			name:      "no parts at all",
			text:      line(120),
			wantLarge: 1,
			wantSmall: 3,
			locations: []string{""},
		},
		{
			name:      "a division smaller than one chunk",
			text:      "Only three words.",
			wantLarge: 1,
			wantSmall: 1,
			locations: []string{""},
		},
		{
			name:      "a part at offset zero",
			text:      "Beginning\n" + line(60),
			parts:     []domain.PartStart{{Title: "Beginning", Offset: 0}},
			wantLarge: 1,
			wantSmall: 2,
			locations: []string{"Beginning"},
		},
		{
			name:      "text before the first part",
			text:      line(20) + "\nSecond\n" + line(20),
			parts:     []domain.PartStart{{Title: "Second", Offset: len(line(20)) + 1}},
			wantLarge: 2,
			wantSmall: 2,
			locations: []string{"", "Second"},
		},
		{
			name: "parts out of order",
			text: line(20) + "\n" + line(20) + "\n" + line(20),
			parts: []domain.PartStart{
				{Title: "Third", Offset: 2*len(line(20)) + 2},
				{Title: "Second", Offset: len(line(20)) + 1},
			},
			wantLarge: 3,
			wantSmall: 3,
			locations: []string{"", "Second", "Third"},
		},
		{
			name:      "sizes given by configuration",
			text:      line(30),
			sizes:     Sizes{Large: 10, LargeOverlap: 2, Small: 4, SmallOverlap: 1},
			wantLarge: 4,
			wantSmall: 10,
			locations: []string{""},
		},
		{
			name:      "the whole text is the large chunk",
			text:      "Note\n" + line(30) + "\nHeading\n" + line(30),
			parts:     []domain.PartStart{{Title: "Note", Offset: 0}, {Title: "Heading", Offset: len("Note\n") + len(line(30)) + 1}},
			sizes:     Sizes{Large: Whole},
			wantLarge: 1,
			wantSmall: 2,
			locations: []string{""},
		},
		{
			name:      "an explicit policy filters a division of noise",
			text:      latin + "\n" + noise,
			reads:     Legibility{Alphabetic: DefaultAlphabetic, Dirty: DefaultDirty},
			parts:     []domain.PartStart{{Title: "Prose", Offset: 0}, {Title: "Epigraph", Offset: len(latin) + 1}},
			wantLarge: 1,
			wantSmall: 1,
			locations: []string{"Prose"},
		},
		{
			name:      "prose in three scripts is kept",
			text:      latin + " " + cyrillic + " " + sanskrit,
			wantLarge: 1,
			wantSmall: 1,
			locations: []string{""},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := Cut(test.text, test.parts, test.sizes, test.reads)

			if len(out) != test.wantLarge {
				t.Errorf("large chunks: got %d, want %d", len(out), test.wantLarge)
			}
			if small := countSmallChunks(out); small != test.wantSmall {
				t.Errorf("small chunks: got %d, want %d", small, test.wantSmall)
			}
			if got := locations(out); !equal(got, test.locations) {
				t.Errorf("locations: got %v, want %v", got, test.locations)
			}
			assertCutRules(t, test.text, test.parts, test.sizes, out)
		})
	}
}

// TestCutOneLongLine is the rule that a chunk is bounded in words: a book on
// one line is cut like a book on many.
func TestSplitOneLongLine(t *testing.T) {
	text := line(200000)
	out := Cut(text, nil, Sizes{}, Legibility{})

	if len(out) != 1250 {
		t.Errorf("large chunks: got %d, want 1250", len(out))
	}
	for _, c := range out {
		if words := len(strings.Fields(c.ExtractText(text))); words > DefaultLarge {
			t.Fatalf("large chunk of %d words, at %d", words, c.Start)
		}
	}
	assertCutRules(t, text, nil, Sizes{}, out)
}

// TestCutOverlaps is the rule that two consecutive chunks share words and that
// both of them slice back to the words they share.
func TestSplitOverlaps(t *testing.T) {
	text := "Opening\n" + line(70) + "\nSecond part\n" + latin + " " + sanskrit + "\n" + line(90)
	parts := []domain.PartStart{
		{Title: "Opening", Offset: 0},
		{Title: "Second part", Offset: len("Opening\n") + len(line(70)) + 1},
	}
	const size, overlap = 6, 3
	sizes := Sizes{Large: 25, LargeOverlap: 10, Small: size, SmallOverlap: overlap}
	out := Cut(text, parts, sizes, Legibility{})

	small := flatten(out)
	if len(small) < 2 {
		t.Fatalf("small chunks: got %d, want several", len(small))
	}
	shared := 0
	for i := 0; i+1 < len(small); i++ {
		before, after := strings.Fields(small[i].ExtractText(text)), strings.Fields(small[i+1].ExtractText(text))
		if small[i].Location != small[i+1].Location || len(before) <= size-overlap {
			continue
		}
		want := before[size-overlap:]
		if len(after) < len(want) || !equal(after[:len(want)], want) {
			t.Errorf("chunks at %d and %d share %v and %v", small[i].Start, small[i+1].Start, want, after)
		}
		shared++
	}
	if shared == 0 {
		t.Fatal("no two chunks shared words")
	}
	assertCutRules(t, text, parts, sizes, out)
}

// TestCutKeepsSmallChunksUnderTheLimit is the rule that a small chunk stays
// inside the model's input: the caller gives the limit in characters, and a
// chunk over it is cut further at a word.
func TestSplitKeepsSmallChunksBelowTheLimit(t *testing.T) {
	tests := []struct {
		name  string
		text  string
		limit int
	}{
		{name: "latin", text: strings.Repeat(latin+" ", 20), limit: 40},
		{name: "sanskrit", text: strings.Repeat(sanskrit+" ", 20), limit: 30},
		{name: "cyrillic", text: strings.Repeat(cyrillic+" ", 20), limit: 60},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			sizes := Sizes{Small: 50, Limit: test.limit}
			out := Cut(test.text, nil, sizes, Legibility{})
			observed := 0
			for _, large := range out {
				for _, small := range large.Small {
					if n := utf8.RuneCountInString(small.ExtractText(test.text)); n > test.limit {
						t.Errorf("small chunk of %d characters, limit %d", n, test.limit)
					}
					observed++
				}
			}
			if observed == 0 {
				t.Fatal("no small chunks produced")
			}
			assertCutRules(t, test.text, nil, sizes, out)
		})
	}
}

// TestCutIsPure is what lets a chunk keep an offset and not the text: the same
// text and the same parts give the same offsets, and Cut leaves the parts as it
// found them.
func TestSplitIsPure(t *testing.T) {
	text := line(40) + "\nSecond\n" + line(40) + "\nThird\n" + line(40)
	parts := []domain.PartStart{
		{Title: "Third", Offset: 2*len(line(40)) + len("\nSecond\n") + 1},
		{Title: "Second", Offset: len(line(40)) + 1},
	}
	provided := append([]domain.PartStart(nil), parts...)
	sizes := Sizes{Large: 12, Small: 5}

	first := Cut(text, provided, sizes, Legibility{})
	second := Cut(text, provided, sizes, Legibility{})

	if !isSame(first, second) {
		t.Error("two cuts of the same text disagree")
	}
	for i := range provided {
		if provided[i] != parts[i] {
			t.Errorf("Cut changed the parts it was given: %v, want %v", provided[i], parts[i])
		}
	}
}

// TestCutNothing covers the texts that carry no words.
func TestSplitNothing(t *testing.T) {
	for _, text := range []string{"", "   \n\t\n  "} {
		if out := Cut(text, nil, Sizes{}, Legibility{}); out != nil {
			t.Errorf("Cut(%q) produced %d chunks", text, len(out))
		}
		if out := Cut(text, nil, Sizes{Large: Whole}, Legibility{}); out != nil {
			t.Errorf("Cut(%q) as one chunk produced %d chunks", text, len(out))
		}
	}
}

func assertCutRules(t *testing.T, text string, parts []domain.PartStart, sizes Sizes, out []Chunk) {
	t.Helper()
	s := sizes.Resolve()
	bounds := boundaries(text, parts)

	ascending := -1
	for _, large := range out {
		if large.Start <= ascending {
			t.Errorf("large chunk at %d does not follow the one before it", large.Start)
		}
		ascending = large.Start
		wordBounded(t, text, large)
		if s.Large != Whole {
			assertWithinParts(t, bounds, large)
			assertPartName(t, parts, large)
			if words := len(strings.Fields(large.ExtractText(text))); words > s.Large {
				t.Errorf("large chunk of %d words, bound %d", words, s.Large)
			}
		}
		for _, small := range large.Small {
			wordBounded(t, text, small)
			assertWithinParts(t, bounds, small)
			assertPartName(t, parts, small)
			if words := len(strings.Fields(small.ExtractText(text))); words > s.Small {
				t.Errorf("small chunk of %d words, bound %d", words, s.Small)
			}
			if n := utf8.RuneCountInString(small.ExtractText(text)); n > s.Limit {
				t.Errorf("small chunk of %d characters, limit %d", n, s.Limit)
			}
			if middle := small.Start + small.Length/2; middle < large.Start || middle >= large.Start+large.Length {
				t.Errorf("small chunk at %d is centered outside its large chunk at %d", small.Start, large.Start)
			}
		}
	}
}

func wordBounded(t *testing.T, text string, c Chunk) {
	t.Helper()
	if c.Start < 0 || c.Length <= 0 || c.Start+c.Length > len(text) {
		t.Fatalf("chunk %d+%d is not inside %d bytes of text", c.Start, c.Length, len(text))
	}
	if body := c.ExtractText(text); body != strings.TrimSpace(body) {
		t.Errorf("chunk at %d carries space at an end: %q", c.Start, body)
	}
}

func assertWithinParts(t *testing.T, bounds []int, c Chunk) {
	t.Helper()
	for _, item := range bounds {
		if c.Start < item && item < c.Start+c.Length {
			t.Errorf("chunk %d+%d runs across the part at %d", c.Start, c.Length, item)
		}
	}
}

func assertPartName(t *testing.T, parts []domain.PartStart, c Chunk) {
	t.Helper()
	ordered := append([]domain.PartStart(nil), parts...)
	sort.SliceStable(ordered, func(i, j int) bool { return ordered[i].Offset < ordered[j].Offset })
	want := ""
	for _, p := range ordered {
		if p.Offset <= c.Start {
			want = p.Title
		}
	}
	if c.Location != want {
		t.Errorf("chunk at %d says it is in %q, want %q", c.Start, c.Location, want)
	}
}

func boundaries(text string, parts []domain.PartStart) []int {
	var out []int
	for _, p := range parts {
		if p.Offset > 0 && p.Offset < len(text) {
			out = append(out, p.Offset)
		}
	}
	sort.Ints(out)
	return out
}

func countSmallChunks(out []Chunk) int {
	n := 0
	for _, c := range out {
		n += len(c.Small)
	}
	return n
}

func locations(out []Chunk) []string {
	var observed []string
	for _, c := range out {
		if len(observed) == 0 || observed[len(observed)-1] != c.Location {
			observed = append(observed, c.Location)
		}
	}
	return observed
}

func equal(got, want []string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if got[i] != want[i] {
			return false
		}
	}
	return true
}

func isSame(a, b []Chunk) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Start != b[i].Start || a[i].Length != b[i].Length || a[i].Location != b[i].Location {
			return false
		}
		if !isSame(a[i].Small, b[i].Small) {
			return false
		}
	}
	return true
}

func flatten(out []Chunk) []Chunk {
	var small []Chunk
	for _, large := range out {
		small = append(small, large.Small...)
	}
	return small
}

// A chunk is cut in words and bounded in characters, while a model truncates in
// tokens. The bound is a floor over every script: transliterated Sanskrit takes
// several tokens a word, and a chunk the model silently truncates is a chunk
// indexed for text it does not contain.
func TestAChunkIsBoundedBelowTheModelsLimit(t *testing.T) {
	if got := GetCharacterBound(0); got != DefaultLimit {
		t.Errorf("a model that said nothing gives %d", got)
	}
	if got := GetCharacterBound(256); got >= 256*4 {
		t.Errorf("256 tokens allow %d characters, which is not a floor", got)
	}
	if got := GetCharacterBound(256); got != 512 {
		t.Errorf("256 tokens allow %d characters, want 512", got)
	}
	if GetCharacterBound(256) <= 0 {
		t.Error("a model with a limit allows nothing")
	}
	// More tokens allow more characters, and the two move together.
	if GetCharacterBound(512) <= GetCharacterBound(256) {
		t.Error("twice the tokens do not allow more characters")
	}
}

// TestCutUsesTheDefaultSizes is the rule that a zero size takes its default: a
// small chunk holds fifty words and the next begins ten words before its end.
func TestSplitUsesTheDefaultSizes(t *testing.T) {
	text := line(120)
	small := flatten(Cut(text, nil, Sizes{}, Legibility{}))
	if len(small) < 2 {
		t.Fatalf("small chunks: got %d, want several", len(small))
	}
	first := strings.Fields(small[0].ExtractText(text))
	second := strings.Fields(small[1].ExtractText(text))
	if len(first) != 50 {
		t.Fatalf("first small chunk holds %d words, want 50", len(first))
	}
	if !equal(second[:10], first[40:]) {
		t.Errorf("second chunk begins %v, want the last ten words of the first %v", second[:10], first[40:])
	}
}

// TestCutDefaultLimit is the rule that a small chunk holds at most a thousand
// characters when the caller names no limit, and a longer word is cut at it.
func TestSplitDefaultLimit(t *testing.T) {
	tests := []struct {
		name   string
		runes  int
		chunks int
	}{
		{name: "a word at the limit is one chunk", runes: 1000, chunks: 1},
		{name: "a word over the limit is cut at the limit", runes: 1001, chunks: 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			out := Cut(strings.Repeat("a", test.runes), nil, Sizes{}, Legibility{})
			if got := countSmallChunks(out); got != test.chunks {
				t.Errorf("small chunks: got %d, want %d", got, test.chunks)
			}
		})
	}
}

// TestResolveKeepsAnOverlapNonNegative is the rule that a negative overlap
// means none.
func TestResolveKeepsAnOverlapNonNegative(t *testing.T) {
	got := Sizes{LargeOverlap: -5, SmallOverlap: -3}.Resolve()
	if got.LargeOverlap != 0 || got.SmallOverlap != 0 {
		t.Errorf("overlaps: got %d and %d, want 0 and 0", got.LargeOverlap, got.SmallOverlap)
	}
}

func TestSplitBreaksAWordLongerThanTheLimitIntoSmallChunks(t *testing.T) {
	text := strings.Repeat("漢字仮名", 50)
	sizes := Sizes{Small: 50, Limit: 40}

	covered := 0
	for _, large := range Cut(text, nil, sizes, Legibility{}) {
		for _, small := range large.Small {
			if n := utf8.RuneCountInString(small.ExtractText(text)); n > sizes.Limit {
				t.Errorf("small chunk of %d characters, limit %d", n, sizes.Limit)
			}
			covered += small.Length
		}
	}
	if covered < len(text) {
		t.Errorf("small chunks cover %d of %d bytes: a word longer than the limit is dropped", covered, len(text))
	}
}

func TestCharacterBoundAllowsTwoCharactersForAToken(t *testing.T) {
	for tokens, want := range map[int]int{-5: DefaultLimit, 1: 2, 100: 200} {
		if got := GetCharacterBound(tokens); got != want {
			t.Errorf("GetCharacterBound(%d) = %d, want %d", tokens, got, want)
		}
	}
}

func TestSingleWordAndCharacterLimits(t *testing.T) {
	sizes := Sizes{Large: 1, Small: 1, Limit: 1, LargeOverlap: -1, SmallOverlap: -1}.Resolve()
	if sizes.Large != 1 || sizes.Small != 1 || sizes.Limit != 1 || sizes.LargeOverlap != 0 || sizes.SmallOverlap != 0 {
		t.Errorf("sizes = %+v, want single words and no overlap", sizes)
	}
	whole := Sizes{Large: Whole, LargeOverlap: 3}.Resolve()
	if whole.LargeOverlap != 3 {
		t.Errorf("whole overlap = %d, want 3", whole.LargeOverlap)
	}
}

func TestResolveFillsTheSizesThatAreNotSet(t *testing.T) {
	got := (Sizes{}).Resolve()
	if got.Large != DefaultLarge || got.Small != DefaultSmall ||
		got.LargeOverlap != DefaultLargeOverlap || got.SmallOverlap != DefaultSmallOverlap ||
		got.Limit != DefaultLimit {
		t.Errorf("Resolve() = %+v, want the defaults", got)
	}
}

func TestResolveKeepsTheSizesWithinTheirBounds(t *testing.T) {
	clamped := (Sizes{Large: -99, Small: 5, LargeOverlap: -2, SmallOverlap: 10, Limit: -1}).Resolve()
	if clamped.Large != Whole || clamped.LargeOverlap != 0 || clamped.SmallOverlap != 4 || clamped.Limit != DefaultLimit {
		t.Errorf("Resolve() of sizes out of bounds = %+v", clamped)
	}
	full := (Sizes{Large: 100, LargeOverlap: 100, Small: 20, SmallOverlap: 20}).Resolve()
	if full.LargeOverlap != 99 || full.SmallOverlap != 19 {
		t.Errorf("Resolve() of overlaps as large as their sizes = %+v", full)
	}
}

func TestDivideTextSortsThePartsAndDropsTheOnesOutsideTheText(t *testing.T) {
	text := "alpha beta gamma delta"
	divs := divideText(text, []domain.PartStart{
		{Offset: -1, Title: "neg"},
		{Offset: len(text), Title: "end"},
		{Offset: 11, Title: "p2"},
		{Offset: 6, Title: "p1"},
	})
	if len(divs) != 3 || divs[0].from != 0 || divs[0].to != 6 || divs[0].location != "" ||
		divs[1].from != 6 || divs[1].to != 11 || divs[1].location != "p1" ||
		divs[2].from != 11 || divs[2].to != len(text) || divs[2].location != "p2" {
		t.Errorf("divideText = %+v", divs)
	}
}

func TestAWholeTextNamesThePartOfEachSmallChunk(t *testing.T) {
	text := "alpha beta gamma delta epsilon zeta"
	parts := []domain.PartStart{{Offset: 0, Title: "Intro"}, {Offset: 17, Title: "Body"}}
	chunks := CutChunks(text, parts, Sizes{Large: Whole, Small: 2, SmallOverlap: 1, Limit: 20}, Legibility{Alphabetic: -1, Dirty: -1}, func(c Chunk, _ bool) domain.Chunk {
		return domain.Chunk{Start: c.Start, Length: c.Length, Location: c.Location}
	})
	if len(chunks) != 1 || len(chunks[0].Small) < 3 {
		t.Fatalf("CutChunks = %+v, want one chunk with three small ones or more", chunks)
	}
	first, last := chunks[0].Small[0], chunks[0].Small[len(chunks[0].Small)-1]
	if first.Location != "Intro" || last.Location != "Body" {
		t.Errorf("small locations = %q .. %q, want Intro .. Body", first.Location, last.Location)
	}
}

func TestSmallChunksRespectExactLimitsAndSkipInvalidPieces(t *testing.T) {
	for _, tc := range []struct {
		text  string
		limit int
		want  []string
	}{
		{"a  b", 4, []string{"a  b"}},
		{"a b c d e", 4, []string{"a b", "c d", "e"}},
		{"a   b c", 4, []string{"c"}},
	} {
		chunks := Cut(tc.text, nil, Sizes{Large: Whole, Small: 10, Limit: tc.limit}, Legibility{})
		if len(chunks) != 1 {
			t.Fatalf("chunks = %+v, want one large chunk", chunks)
		}
		var got []string
		for _, small := range chunks[0].Small {
			got = append(got, small.ExtractText(tc.text))
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("%q: small chunks = %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestLegibilityFiltersLargeAndSmallChunksIndependently(t *testing.T) {
	const text = "12 ab"
	for _, size := range []int{1, Whole} {
		chunks := Cut(text, nil, Sizes{Large: size, Small: 1}, Legibility{Alphabetic: 0.5, Dirty: -1})
		if len(chunks) != 1 || len(chunks[0].Small) != 1 || chunks[0].Small[0].ExtractText(text) != "ab" {
			t.Errorf("size %d: chunks = %+v, want only ab as a small chunk", size, chunks)
		}
	}
	if chunks := Cut("12", nil, Sizes{Large: Whole}, Legibility{Alphabetic: 0.5, Dirty: -1}); len(chunks) != 0 {
		t.Errorf("digits produced %+v, want no chunks", chunks)
	}
}

func TestSplitEndsASmallChunkBeforeTheWordThatPassesTheLimit(t *testing.T) {
	text := "aaaa bbbb cccc " + strings.Repeat("x", 30)
	large := Cut(text, nil, Sizes{Large: 10, Small: 10, LargeOverlap: 0, SmallOverlap: 0, Limit: 12}, Legibility{Alphabetic: -1, Dirty: -1})
	if len(large) != 1 {
		t.Fatalf("Cut = %+v, want one large chunk", large)
	}
	var texts []string
	for _, c := range large[0].Small {
		texts = append(texts, c.ExtractText(text))
	}
	if want := []string{"aaaa bbbb", "cccc", strings.Repeat("x", 12), strings.Repeat("x", 12), strings.Repeat("x", 6)}; !slices.Equal(texts, want) {
		t.Errorf("small texts = %q, want %q", texts, want)
	}
}
