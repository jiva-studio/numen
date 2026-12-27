package chunking

import (
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
)

func TestChunkingBoundariesAndHelpers(t *testing.T) {
	if got := GetCharacterBound(0); got != DefaultLimit {
		t.Errorf("GetCharacterBound(0) = %d, want %d", got, DefaultLimit)
	}
	if got := GetCharacterBound(-5); got != DefaultLimit {
		t.Errorf("GetCharacterBound(-5) = %d, want %d", got, DefaultLimit)
	}
	if got := GetCharacterBound(100); got != 200 {
		t.Errorf("GetCharacterBound(100) = %d, want 200", got)
	}

	// Sizes.Resolve defaults and clamping.
	resolved := (Sizes{}).Resolve()
	if resolved.Large != DefaultLarge || resolved.Small != DefaultSmall ||
		resolved.LargeOverlap != DefaultLargeOverlap || resolved.SmallOverlap != DefaultSmallOverlap ||
		resolved.Limit != DefaultLimit {
		t.Errorf("default Resolve() = %+v", resolved)
	}
	clamped := (Sizes{Large: -99, Small: 5, LargeOverlap: -2, SmallOverlap: 10, Limit: -1}).Resolve()
	if clamped.Large != Whole || clamped.LargeOverlap != 0 || clamped.SmallOverlap != 4 || clamped.Limit != DefaultLimit {
		t.Errorf("clamped Resolve() = %+v", clamped)
	}
	full := (Sizes{Large: 100, LargeOverlap: 100, Small: 20, SmallOverlap: 20}).Resolve()
	if full.LargeOverlap != 99 || full.SmallOverlap != 19 {
		t.Errorf("Resolve() of overlaps as large as their sizes = %+v", full)
	}

	// Legibility.resolve defaults.
	leg := (Legibility{}).resolve()
	if leg.Alphabetic != DefaultAlphabetic || leg.Dirty != DefaultDirty {
		t.Errorf("Legibility.resolve() = %+v", leg)
	}

	// divideText filters out-of-bounds parts and sorts stably.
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

	// Cut with Whole across multiple divisions and CutChunks builder.
	wholeText := "alpha beta gamma delta epsilon zeta"
	parts := []domain.PartStart{{Offset: 0, Title: "Intro"}, {Offset: 17, Title: "Body"}}
	chunks := CutChunks(wholeText, parts, Sizes{Large: Whole, Small: 2, SmallOverlap: 1, Limit: 20}, Legibility{Alphabetic: -1, Dirty: -1}, func(c Chunk, _ bool) domain.Chunk {
		return domain.Chunk{Start: c.Start, Length: c.Length, Location: c.Location}
	})
	if len(chunks) != 1 || len(chunks[0].Small) < 3 {
		t.Fatalf("CutChunks(Whole) = %+v", chunks)
	}
	if chunks[0].Small[0].Location != "Intro" || chunks[0].Small[len(chunks[0].Small)-1].Location != "Body" {
		t.Errorf("small locations = %q .. %q", chunks[0].Small[0].Location, chunks[0].Small[len(chunks[0].Small)-1].Location)
	}

	// Cut with whitespace-only text returns nil; illegible text returns nil.
	if got := Cut("   \n\t  ", nil, Sizes{Large: Whole}, Legibility{}); len(got) != 0 {
		t.Errorf("Cut(whitespace, Whole) = %+v, want nil", got)
	}
	if got := Cut("   \n\t  ", nil, Sizes{Large: 5}, Legibility{}); len(got) != 0 {
		t.Errorf("Cut(whitespace, 5) = %+v, want nil", got)
	}
	if got := Cut("12345 67890 !@#$%", nil, Sizes{Large: Whole}, Legibility{}); len(got) != 0 {
		t.Errorf("Cut(illegible, Whole) = %+v, want nil", got)
	}

	// splitAtLimit splits long run of words, and a single word over the limit is cut at the limit.
	longText := "aaaa bbbb cccc " + strings.Repeat("x", 30)
	cutLimit := Cut(longText, nil, Sizes{Large: 10, Small: 10, LargeOverlap: 0, SmallOverlap: 0, Limit: 12}, Legibility{Alphabetic: -1, Dirty: -1})
	if len(cutLimit) != 1 || len(cutLimit[0].Small) != 5 {
		t.Fatalf("Cut(limit=12) = %+v, want 1 large with 5 small chunks (the 30-char word cut in three)", cutLimit)
	}
	var texts []string
	for _, c := range cutLimit[0].Small {
		texts = append(texts, c.ExtractText(longText))
	}
	if want := []string{"aaaa bbbb", "cccc", strings.Repeat("x", 12), strings.Repeat("x", 12), strings.Repeat("x", 6)}; !slices.Equal(texts, want) {
		t.Errorf("small texts = %q, want %q", texts, want)
	}

	// enclose places small chunks in enclosing large chunk and skips chunks outside any large chunk.
	large := []Chunk{{Start: 10, Length: 20}, {Start: 25, Length: 20}}
	small := []Chunk{
		{Start: 0, Length: 4},  // middle 2 < 10 -> skipped
		{Start: 12, Length: 6}, // middle 15 -> large[0]
		{Start: 28, Length: 8}, // middle 32 -> large[1] (fully enclosed in large[1])
		{Start: 60, Length: 4}, // middle 62 >= 45 -> breaks
	}
	enclosed := enclose(large, small)
	if len(enclosed[0].Small) != 1 || enclosed[0].Small[0].Start != 12 {
		t.Errorf("enclosed[0].Small = %+v", enclosed[0].Small)
	}
	if len(enclosed[1].Small) != 1 || enclosed[1].Small[0].Start != 28 {
		t.Errorf("enclosed[1].Small = %+v", enclosed[1].Small)
	}
}
