package search

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestFindSpansWordBoundariesCJKAndMerge(t *testing.T) {
	if got := findSpans("", "hello"); got != nil {
		t.Fatalf("empty text = %v", got)
	}
	if got := findSpans("hello", "   "); got != nil {
		t.Fatalf("blank query = %v", got)
	}

	// Multi-word query requires whole-word match for earlier words and prefix match for last word.
	spans := findSpans("cat category catalog", "cat cata")
	want := []domain.UnitRange{{Start: 0, End: 3}, {Start: 13, End: 17}}
	if !slices.Equal(spans, want) {
		t.Fatalf("spans = %v, want %v", spans, want)
	}

	// CJK characters are not word runes, so they match inside continuous CJK text.
	for _, r := range []rune{'漢', 'あ', 'ア', '한'} {
		if !isCJKRune(r) || isWordRune(r) {
			t.Fatalf("rune %c should be CJK and not word rune", r)
		}
	}
	if !isWordRune('a') || !isWordRune('5') || isWordRune('-') {
		t.Fatalf("isWordRune mismatch")
	}
	cjkSpans := findSpans("日本語テスト", "語テ")
	if len(cjkSpans) != 1 || cjkSpans[0] != (domain.UnitRange{Start: 2, End: 4}) {
		t.Fatalf("CJK spans = %v", cjkSpans)
	}

	// Surrogate pairs count as 2 UTF-16 code units.
	emojiSpans := findSpans("😀 hello", "hello")
	if len(emojiSpans) != 1 || emojiSpans[0] != (domain.UnitRange{Start: 3, End: 8}) {
		t.Fatalf("emoji spans = %v, want [{3 8}]", emojiSpans)
	}

	// mergeRanges sorts and merges overlapping and adjacent ranges.
	merged := mergeRanges([]domain.UnitRange{
		{Start: 10, End: 12},
		{Start: 2, End: 5},
		{Start: 5, End: 8},
		{Start: 3, End: 6},
	})
	if !slices.Equal(merged, []domain.UnitRange{{Start: 2, End: 8}, {Start: 10, End: 12}}) {
		t.Fatalf("merged = %v", merged)
	}
	single := []domain.UnitRange{{Start: 1, End: 2}}
	if !slices.Equal(mergeRanges(single), single) {
		t.Fatalf("single mergeRanges mismatch")
	}
}

func TestSnippetWindowAndClipping(t *testing.T) {
	// Text <= glancing returns verbatim.
	short := strings.Repeat("a", glancing)
	gotText, gotSpans := getTextAround(short, []domain.UnitRange{{Start: 1, End: 3}}, 0)
	if gotText != short || len(gotSpans) != 1 {
		t.Fatalf("short text = (%d, %v)", len(gotText), gotSpans)
	}

	// Long text with span past leading adds leading and trailing ellipses and shifts span by +1.
	longText := strings.Repeat("a", 100) + "needle" + strings.Repeat("b", 300)
	snip, spans := getTextAround(longText, []domain.UnitRange{{Start: 100, End: 106}}, 0)
	if !strings.HasPrefix(snip, "…") || !strings.HasSuffix(snip, "…") {
		t.Fatalf("expected both ellipses, got %q", snip)
	}
	if len(spans) != 1 || spans[0] != (domain.UnitRange{Start: leading + 1, End: leading + 7}) {
		t.Fatalf("shifted spans = %v", spans)
	}

	// Long text with no spans centers around from and clips cleanly at end without trailing ellipsis.
	tailSnip, tailSpans := getTextAround(longText, nil, len(longText)-10)
	if !strings.HasPrefix(tailSnip, "…") || strings.HasSuffix(tailSnip, "…") || len(tailSpans) != 0 {
		t.Fatalf("tail snippet = (%q, %v)", tailSnip, tailSpans)
	}

	// readAround returns empty when index > len(text) and aligns on UTF-8 rune boundaries.
	if s, off := readAround("abc", 10); s != "" || off != 0 {
		t.Fatalf("out-of-bounds readAround = (%q, %d)", s, off)
	}
	huge := strings.Repeat("я", reach+50)
	window, offset := readAround(huge, reach+1)
	if !utf8.ValidString(window) || offset <= 0 {
		t.Fatalf("utf8 readAround invalid: valid=%v offset=%d", utf8.ValidString(window), offset)
	}

	// cutSnippets processes each result.
	snippets := cutSnippets([]domain.SearchResult{
		{Text: "hello world", MatchOffset: 0},
		{Text: "second world", MatchOffset: 7},
	}, "world")
	if len(snippets) != 2 || len(snippets[0].Ranges) != 1 || len(snippets[1].Ranges) != 1 {
		t.Fatalf("cutSnippets = %+v", snippets)
	}

	// getOpeningRune / getClosingRune edge bounds past end.
	units := []int{0, 1, 2}
	if got := getOpeningRune(units, 99); got != 2 {
		t.Fatalf("getOpeningRune past end = %d", got)
	}
	if got := getClosingRune(units, 99); got != 2 {
		t.Fatalf("getClosingRune past end = %d", got)
	}
}
