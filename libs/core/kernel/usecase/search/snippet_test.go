package search

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestSpansRespectDigitBoundariesAndSurrogatePairs(t *testing.T) {
	const text = "😀abc2 2abc ABC abc2"
	for _, tc := range []struct {
		query string
		want  []domain.UnitRange
	}{
		{"abc end", []domain.UnitRange{{Start: 12, End: 15}}},
		{"abc", []domain.UnitRange{{Start: 2, End: 5}, {Start: 12, End: 15}, {Start: 16, End: 19}}},
		{"abc2", []domain.UnitRange{{Start: 2, End: 6}, {Start: 16, End: 20}}},
	} {
		if got := findSpans(text, tc.query); !slices.Equal(got, tc.want) {
			t.Errorf("%q spans: %v, want %v", tc.query, got, tc.want)
		}
	}
}

func TestSnippetClipsHighlightsAtTheWindowEdge(t *testing.T) {
	spans := []domain.UnitRange{{Start: 90, End: 95}, {Start: 269, End: 275}, {Start: 280, End: 290}}
	text, got := getTextAround(strings.Repeat("x", 400), spans, 300)
	want := []domain.UnitRange{{Start: 61, End: 66}, {Start: 240, End: 241}}
	if text != "…"+strings.Repeat("x", 240)+"…" || !slices.Equal(got, want) {
		t.Fatalf("snippet: %q, spans: %v, want %v", text, got, want)
	}
}

func TestSnippetIncludesBothCharactersAtSplitSurrogatePairs(t *testing.T) {
	middle := "😀" + strings.Repeat("x", 238) + "😀"
	text := strings.Repeat("x", 39) + middle + strings.Repeat("x", 40)
	got, spans := getTextAround(text, nil, 100)
	if got != "…"+middle+"…" || len(spans) != 0 {
		t.Fatalf("snippet: %q, spans: %v", got, spans)
	}
}

func TestReadAroundExtendsBothEdgesToWholeRunes(t *testing.T) {
	const radius = 1920
	middle := "😀" + strings.Repeat("x", 2*radius-4) + "😀"
	text := "a" + middle + "b"
	got, offset := readAround(text, 1+radius+2)
	if got != middle || offset != radius+2 {
		t.Fatalf("read %d bytes at offset %d, want %d bytes at %d", len(got), offset, len(middle), radius+2)
	}
}

func TestReadAroundHandlesOffsetsAtAndPastTheEnd(t *testing.T) {
	const text = "river"
	got, offset := readAround(text, len(text))
	if got != text || offset != len(text) {
		t.Fatalf("at end: %q at %d", got, offset)
	}
	got, offset = readAround(text, len(text)+1)
	if got != "" || offset != 0 {
		t.Fatalf("past end: %q at %d", got, offset)
	}
}

func TestSpansFindsMatchedWordsInResult(t *testing.T) {
	for _, c := range []struct {
		name  string
		text  string
		query string
		want  []domain.UnitRange
	}{
		{name: "nothing typed", text: "no engine is more efficient", query: "  "},
		{name: "nothing to read", text: "", query: "engine"},
		{
			name:  "one word, wherever it stands",
			text:  "no engine beats a reversible engine",
			query: "engine",
			want:  []domain.UnitRange{{Start: 3, End: 9}, {Start: 29, End: 35}},
		},
		{
			name:  "each word typed, in the order the spans stand",
			text:  "heat and work",
			query: "work heat",
			want:  []domain.UnitRange{{Start: 0, End: 4}, {Start: 9, End: 13}},
		},
		{
			name:  "case is folded and nothing else is",
			text:  "Entropy is not entropy",
			query: "ENTROPY",
			want:  []domain.UnitRange{{Start: 0, End: 7}, {Start: 15, End: 22}},
		},
		{
			// The index matched a word. A run of the same letters inside another word is not
			// that word, and marking it would indicate a search result for something not typed.
			name:  "letters standing inside another word are not marked",
			text:  "the party started early",
			query: "art",
		},
		{
			// The last word typed may still be growing, and the index reached it
			// by its opening. Every word before it is finished.
			name:  "the last word typed matches a word by its opening",
			text:  "a reversible engine",
			query: "revers",
			want:  []domain.UnitRange{{Start: 2, End: 8}},
		},
		{
			name:  "a word before the last one is matched whole",
			text:  "a reversible engine",
			query: "revers engine",
			want:  []domain.UnitRange{{Start: 13, End: 19}},
		},
		{
			name:  "two words naming the same characters come back as one span",
			text:  "entropy again",
			query: "ent entropy",
			want:  []domain.UnitRange{{Start: 0, End: 7}},
		},
		{
			name:  "the spans come back in the order they stand",
			text:  "engine and entropy",
			query: "entropy engine",
			want:  []domain.UnitRange{{Start: 0, End: 6}, {Start: 11, End: 18}},
		},
		{
			name:  "a word the person did not type is not marked",
			text:  "no engine beats a reversible engine",
			query: "demon",
		},
		{
			// Counted the way a client counts text, so a character outside the
			// basic plane moves what follows it by two and not by one.
			name:  "past a character of two code units",
			text:  "👋 engine",
			query: "engine",
			want:  []domain.UnitRange{{Start: 3, End: 9}},
		},
		{
			// Folding a whole string can change how many characters it holds;
			// folded a rune at a time, the offsets still address the text.
			name:  "a letter whose lower case is longer",
			text:  "İstanbul and engine",
			query: "engine",
			want:  []domain.UnitRange{{Start: 13, End: 19}},
		},
		{
			// Han characters either side of a match are letters by
			// unicode.IsLetter, but Chinese holds no whitespace between words,
			name:  "a Chinese word with no space around it",
			text:  "这是一个测试",
			query: "测试",
			want:  []domain.UnitRange{{Start: 4, End: 6}},
		},
		{
			// Hangul syllables are letters the same way Han characters are, and
			// Korean attaches particles straight onto the word before them with
			// no space either.
			name:  "a Korean word with no space around it",
			text:  "이것은테스트입니다",
			query: "테스트",
			want:  []domain.UnitRange{{Start: 3, End: 6}},
		},
		{
			// Japanese mixes Hiragana, Katakana and Han with no space between
			// them, and a match can open right after any of the three.
			name:  "a Japanese word mixing scripts with no space around it",
			text:  "これは日本語のテストです",
			query: "テスト",
			want:  []domain.UnitRange{{Start: 7, End: 10}},
		},
		{
			// A Han run is directly adjacent to a Latin word with no space between them; the
			// match on the Latin side still opens only where the Latin word itself begins.
			name:  "a Latin word standing against a Chinese run with no space",
			text:  "测试test",
			query: "test",
			want:  []domain.UnitRange{{Start: 2, End: 6}},
		},
		{
			name:  "the last word does not mark a word with another beginning",
			text:  "cat category catalog",
			query: "cat cata",
			want:  []domain.UnitRange{{Start: 0, End: 3}, {Start: 13, End: 17}},
		},
		{
			name:  "a match of two Japanese scripts",
			text:  "日本語テスト",
			query: "語テ",
			want:  []domain.UnitRange{{Start: 2, End: 4}},
		},
		{
			// A run of the same letters inside a Latin word is not that word:
			// Latin words still need a letter boundary, which a CJK character
			// never does.
			name:  "letters standing inside a Latin word are still not marked",
			text:  "concatenate",
			query: "cat",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := findSpans(c.text, c.query)
			if len(got) != len(c.want) {
				t.Fatalf("spans(%q, %q) = %+v, want %+v", c.text, c.query, got, c.want)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("spans(%q, %q) = %+v, want %+v", c.text, c.query, got, c.want)
				}
			}
		})
	}
}

func TestGetTextAroundSplitsResultToGlanceWindow(t *testing.T) {
	long := func(n int) string {
		out := make([]rune, n)
		for i := range out {
			out[i] = 'a'
		}
		return string(out)
	}

	t.Run("a passage short enough is left as it stands", func(t *testing.T) {
		text := "no engine beats a reversible engine"
		pos := findSpans(text, "engine")

		trimmed, retainedSpans := getTextAround(text, pos, 0)
		if trimmed != text {
			t.Errorf("cut %q, want it whole", trimmed)
		}
		if len(retainedSpans) != len(pos) || retainedSpans[0] != pos[0] {
			t.Errorf("kept %+v, want %+v", retainedSpans, pos)
		}
	})

	t.Run("a long passage opens on the words about the first span", func(t *testing.T) {
		text := long(500) + " engine " + long(500)
		trimmedVal, retainedVal := getTextAround(text, findSpans(text, "engine"), 0)

		if len([]rune(trimmedVal)) > glancing+2 {
			t.Errorf("cut is %d characters, want no more than %d and two marks",
				len([]rune(trimmedVal)), glancing)
		}
		if len(retainedVal) != 1 {
			t.Fatalf("kept %+v spans, want the one that is inside the window", retainedVal)
		}
		if got := string([]rune(trimmedVal)[retainedVal[0].Start:retainedVal[0].End]); got != "engine" {
			t.Errorf("the span is on %q, want it still on the word", got)
		}
		if !strings.HasPrefix(trimmedVal, "…") || !strings.HasSuffix(trimmedVal, "…") {
			t.Errorf("cut %q…%q, want it to say it was cut at both ends",
				trimmedVal[:6], trimmedVal[len(trimmedVal)-6:])
		}
	})

	t.Run("a long passage with nothing marked opens at its beginning", func(t *testing.T) {
		text := "The vault format is not settled. " + long(500)
		trimmedItem, retainedItem := getTextAround(text, nil, 0)

		if !strings.HasPrefix(trimmedItem, "The vault format") {
			t.Errorf("cut opens on %q, want the beginning of the passage", trimmedItem[:20])
		}
		if strings.HasPrefix(trimmedItem, "…") {
			t.Errorf("cut %q says something is before the beginning", trimmedItem[:6])
		}
		if len(retainedItem) != 0 {
			t.Errorf("kept %+v, want nothing marked", retainedItem)
		}
	})

	t.Run("a span near the end of a passage opens the window all the same", func(t *testing.T) {
		text := long(500) + " engine ends here"
		trimmedRecord, retainedRecord := getTextAround(text, findSpans(text, "engine"), 0)

		if len(retainedRecord) != 1 {
			t.Fatalf("kept %+v spans, want the one that matched", retainedRecord)
		}
		// The mark for the omitted text precedes the text, so the span begins one unit
		// later than the words before it.
		if retainedRecord[0].Start > leading+1 {
			t.Errorf("the span opens %d units in, want no more than %d",
				retainedRecord[0].Start, leading+1)
		}
		if got := string([]rune(trimmedRecord)[retainedRecord[0].Start:retainedRecord[0].End]); got != "engine" {
			t.Errorf("the span is on %q, want it still on the word", got)
		}
		if !strings.HasSuffix(trimmedRecord, "ends here") {
			t.Errorf("cut ends on %q, want the end of the passage", trimmedRecord[len(trimmedRecord)-12:])
		}
	})

	t.Run("a span near the end of a passage of two bytes a character", func(t *testing.T) {
		text := strings.Repeat("слово ", 200) + "дышать не можем"
		trimmedEntry, retainedEntry := getTextAround(text, findSpans(text, "дышать"), 0)

		if len(retainedEntry) != 1 {
			t.Fatalf("kept %+v spans, want the one that matched", retainedEntry)
		}
		if got := string([]rune(trimmedEntry)[retainedEntry[0].Start:retainedEntry[0].End]); got != "дышать" {
			t.Errorf("the span is on %q, want it still on the word", got)
		}
	})

	t.Run("a span left outside the window is dropped", func(t *testing.T) {
		text := "engine " + long(600) + " engine"
		offset := findSpans(text, "engine")
		if len(offset) != 2 {
			t.Fatalf("the passage holds %d spans, want 2", len(offset))
		}

		_, retainedData := getTextAround(text, offset, 0)
		if len(retainedData) != 1 {
			t.Errorf("kept %+v, want only the span the window holds", retainedData)
		}
	})

	t.Run("spans stay counted the way a client counts text", func(t *testing.T) {
		text := "👋 " + long(400) + " engine " + long(400)
		trimmedData, retained1 := getTextAround(text, findSpans(text, "engine"), 0)

		if len(retained1) != 1 {
			t.Fatalf("kept %+v spans, want 1", retained1)
		}
		// Read back through UTF-16, which is what the client slices with.
		units := utf16.Encode([]rune(trimmedData))
		if got := string(utf16.Decode(units[retained1[0].Start:retained1[0].End])); got != "engine" {
			t.Errorf("the span reads %q through UTF-16, want %q", got, "engine")
		}
	})
}

func TestGetTextAroundOpensOnHitWhenNoWordMatched(t *testing.T) {
	long := strings.Repeat("a", 500)
	text := long + " Alice Fenn was there " + long

	// Nothing matched a word — this is what a hit by meaning looks like — and
	// the chunk that did match begins where the sentence does.
	trimmed, retainedSpans := getTextAround(text, nil, 501)

	if !strings.Contains(trimmed, "Alice Fenn") {
		t.Errorf("cut %q, want it to hold the words the hit is on", trimmed[:40])
	}
	if len(retainedSpans) != 0 {
		t.Errorf("kept %+v, want nothing marked: no word matched", retainedSpans)
	}
}

func TestSnippetJoinsAdjacentHighlightsAndSkipsEmptySpans(t *testing.T) {
	if got := findSpans("日本語", "日 本"); !slices.Equal(got, []domain.UnitRange{{Start: 0, End: 2}}) {
		t.Errorf("spans = %v, want a single span of 2 units", got)
	}
	spans := []domain.UnitRange{{Start: 61, End: 62}, {Start: 241, End: 242}, {Start: 244, End: 245}}
	text, got := getTextAround(strings.Repeat("a", 400), spans, 0)
	if text != "…"+strings.Repeat("a", 240)+"…" || !slices.Equal(got, []domain.UnitRange{{Start: 61, End: 62}}) {
		t.Errorf("text = %q, spans = %v, want only the first match", text, got)
	}
}

func TestSnippetUnitCountsAtTheUnicodePlaneBoundary(t *testing.T) {
	const text = "\uffff\U00010000 a"
	if got := findSpans(text, "a"); !slices.Equal(got, []domain.UnitRange{{Start: 4, End: 5}}) {
		t.Errorf("spans = %v, want [4,5)", got)
	}
	_, units := getRunes(text)
	if !slices.Equal(units, []int{0, 1, 3, 4, 5}) {
		t.Errorf("units = %v, want [0 1 3 4 5]", units)
	}
}

func TestSnippetsIgnoreAHitPastTheEndOfTheText(t *testing.T) {
	other := domain.SearchResult{Text: "Entropy never decreases in a closed system.", MatchOffset: 0}

	for _, c := range []struct {
		name string
		hit  domain.SearchResult
	}{
		{name: "span cut to nothing", hit: domain.SearchResult{Text: cutSpan("short note", 9000, 3000), MatchOffset: 5000}},
		{name: "note shorter than the hit offset", hit: domain.SearchResult{Text: "short note", MatchOffset: 5000}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := cutSnippetsOrFail(t, []domain.SearchResult{c.hit, other}, "entropy")

			if len(got) != 2 {
				t.Fatalf("cut %d snippets, want 2", len(got))
			}
			if len(got[0].Ranges) != 0 {
				t.Errorf("marked %+v in the shrunk note, want nothing marked", got[0].Ranges)
			}
			if got[1].Text != other.Text {
				t.Errorf("the other result reads %q, want %q", got[1].Text, other.Text)
			}
			if len(got[1].Ranges) != 1 {
				t.Errorf("marked %+v in the other result, want one word", got[1].Ranges)
			}
		})
	}
}

func cutSnippetsOrFail(t *testing.T, found []domain.SearchResult, query string) (out []Snippet) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("cutting snippets panicked on a hit past the end of the text: %v", r)
		}
	}()
	return cutSnippets(found, query)
}

func TestIsWordRuneIsFalseForALetterOfCJK(t *testing.T) {
	for _, r := range "漢あア한" {
		if !isCJKRune(r) || isWordRune(r) {
			t.Errorf("isCJKRune(%c) = %v and isWordRune = %v, want true and false", r, isCJKRune(r), isWordRune(r))
		}
	}
	if !isWordRune('a') || !isWordRune('5') || isWordRune('-') {
		t.Error("isWordRune is not true for a letter and a digit only")
	}
}

func TestMergeRangesJoinsRangesThatMeet(t *testing.T) {
	merged := mergeRanges([]domain.UnitRange{
		{Start: 10, End: 12},
		{Start: 2, End: 5},
		{Start: 5, End: 8},
		{Start: 3, End: 6},
	})
	if !slices.Equal(merged, []domain.UnitRange{{Start: 2, End: 8}, {Start: 10, End: 12}}) {
		t.Errorf("mergeRanges = %v, want [{2 8} {10 12}]", merged)
	}
	single := []domain.UnitRange{{Start: 1, End: 2}}
	if got := mergeRanges(single); !slices.Equal(got, single) {
		t.Errorf("mergeRanges of one range = %v, want %v", got, single)
	}
}

func TestGetTextAroundKeepsATextOfTheLargestSize(t *testing.T) {
	text := strings.Repeat("a", glancing)
	got, spans := getTextAround(text, []domain.UnitRange{{Start: 1, End: 3}}, 0)
	if got != text || len(spans) != 1 {
		t.Fatalf("getTextAround = (%d bytes, %v), want the whole text", len(got), spans)
	}
}

func TestGetTextAroundMovesTheSpanByTheEllipsis(t *testing.T) {
	text := strings.Repeat("a", 100) + "needle" + strings.Repeat("b", 300)
	_, spans := getTextAround(text, []domain.UnitRange{{Start: 100, End: 106}}, 0)
	if len(spans) != 1 || spans[0] != (domain.UnitRange{Start: leading + 1, End: leading + 7}) {
		t.Fatalf("spans = %v, want one that starts at %d", spans, leading+1)
	}
}

func TestGetTextAroundTheEndHasNoEllipsisAfterTheText(t *testing.T) {
	text := strings.Repeat("a", 100) + "needle" + strings.Repeat("b", 300)
	got, spans := getTextAround(text, nil, len(text)-10)
	if !strings.HasPrefix(got, "…") || strings.HasSuffix(got, "…") || len(spans) != 0 {
		t.Fatalf("getTextAround = (%q, %v), want an ellipsis at the start only", got, spans)
	}
}

func TestReadAroundStartsAndEndsAtARune(t *testing.T) {
	if window, offset := readAround("abc", 10); window != "" || offset != 0 {
		t.Errorf("readAround past the end = (%q, %d), want nothing", window, offset)
	}
	window, offset := readAround(strings.Repeat("я", reach+50), reach+1)
	if !utf8.ValidString(window) || offset <= 0 {
		t.Errorf("readAround: valid UTF-8 = %v, offset = %d", utf8.ValidString(window), offset)
	}
}

func TestOpeningAndClosingRunesPastTheEndAreTheLastOne(t *testing.T) {
	units := []int{0, 1, 2}
	if got := getOpeningRune(units, 99); got != 2 {
		t.Errorf("getOpeningRune = %d, want 2", got)
	}
	if got := getClosingRune(units, 99); got != 2 {
		t.Errorf("getClosingRune = %d, want 2", got)
	}
}
