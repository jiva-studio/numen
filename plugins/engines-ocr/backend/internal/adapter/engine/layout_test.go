package engine

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"

	ort "github.com/getcharzp/onnxruntime_purego"
)

func line(x0, y0, x1, y1 int, text string) Line {
	return Line{Box: image.Rect(x0, y0, x1, y1), Text: text, Score: 1}
}
func TestLinesAreGroupedByWhatTheyShareVertically(t *testing.T) {
	// Two runs on one line, and a third beneath them. The one beneath is a line
	// of its own however far left it starts.
	got, _ := Assemble([]Line{
		line(10, 100, 60, 120, "second"),
		line(0, 98, 8, 121, "the"),
		line(0, 140, 90, 160, "line beneath"),
	})
	want := "the second line beneath"
	if got != want {
		t.Errorf("assembled %q, want %q", got, want)
	}
}

func TestALineBrokenByAHyphenContinues(t *testing.T) {
	tests := []struct {
		name string
		ends string
		next string
		want string
	}{
		{name: "a hyphen joins", ends: "under-", next: "standing follows", want: "understanding follows"},
		{name: "a soft hyphen joins", ends: "under\u00ad", next: "standing follows", want: "understanding follows"},
		{name: "a dash between words does not", ends: "a word -", next: "and another", want: "a word - and another"},
		{name: "nothing to join", ends: "a line", next: "another line", want: "a line another line"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			got, _ := Assemble([]Line{
				line(0, 0, 100, 20, c.ends),
				line(0, 40, 100, 60, c.next),
			})
			if got != c.want {
				t.Errorf("assembled %q, want %q", got, c.want)
			}
		})
	}
}

func TestARegionFoundTwiceIsReadOnce(t *testing.T) {
	// The same paragraph, found twice at slightly different bounds, and a
	// heading inside the second of them. Reading all three would say the
	// paragraph twice and the heading twice.
	regions := []Region{
		{Label: "text", Score: 0.9, Rect: image.Rect(0, 0, 100, 100), Order: 1},
		{Label: "text", Score: 0.8, Rect: image.Rect(2, 1, 99, 101), Order: 2},
		{Label: "paragraph_title", Score: 0.7, Rect: image.Rect(10, 10, 90, 20), Order: 3},
		{Label: "text", Score: 0.95, Rect: image.Rect(0, 200, 100, 300), Order: 4},
	}
	filtered := Distinct(regions, 0.6)

	if len(filtered) != 2 {
		var got []string
		for _, r := range filtered {
			got = append(got, r.Label)
		}
		t.Fatalf("kept %d regions (%s), want the two that do not cover each other", len(filtered), strings.Join(got, ", "))
	}
	if filtered[0].Order != 1 || filtered[1].Order != 4 {
		t.Errorf("kept the regions at %d and %d, want 1 and 4", filtered[0].Order, filtered[1].Order)
	}
}

func TestAPageWithoutRegionsHasNoneToRead(t *testing.T) {
	if got := Distinct(nil, 0.6); len(got) != 0 {
		t.Errorf("kept %+v of no regions", got)
	}
}

func TestRegionsAreReturnedInReadingOrder(t *testing.T) {
	// The model returns regions in the order it found them, with the position of
	// each. Sorting on position keeps the second column after the first.
	filtered := Distinct([]Region{
		{Label: "text", Score: 0.9, Rect: image.Rect(200, 0, 300, 100), Order: 3},
		{Label: "text", Score: 0.9, Rect: image.Rect(0, 0, 100, 100), Order: 1},
		{Label: "text", Score: 0.9, Rect: image.Rect(0, 200, 100, 300), Order: 2},
	}, 0.6)

	for i, want := range []int{1, 2, 3} {
		if filtered[i].Order != want {
			t.Errorf("region %d is at %d, want %d", i, filtered[i].Order, want)
		}
	}
}

func TestABoxReadAsNothingIsNotAWord(t *testing.T) {
	// A detector finds a run of words and the recognizer reads nothing in it.
	// Joining that in puts two spaces where the page prints one.
	got, _ := Assemble([]Line{
		line(0, 0, 30, 20, "As the"),
		line(35, 0, 40, 20, ""),
		line(45, 0, 90, 20, "Lord traveled"),
		line(95, 0, 99, 20, "   "),
		line(105, 0, 150, 20, "from Puri"),
	})
	want := "As the Lord traveled from Puri"
	if got != want {
		t.Errorf("assembled %q, want %q", got, want)
	}
}

func TestAJoinedWordPreservesTheHyphenBoxShorterByTheHyphen(t *testing.T) {
	// A hyphen is one byte, or two, or three. What the box covers is what it
	// wrote less the mark that was taken out of it.
	for _, hyphen := range []string{"-", "‐", "‑", "\u00ad"} {
		t.Run(hyphen, func(t *testing.T) {
			first := line(0, 0, 100, 20, "Viśvakoṣa"+hyphen)
			second := line(0, 40, 200, 60, "ṭīkā follows")
			first.Score, second.Score = 0, 0.875
			text, spans := Assemble([]Line{first, second})
			if text != "Viśvakoṣaṭīkā follows" {
				t.Fatalf("assembled %q", text)
			}
			if len(spans) != 2 {
				t.Fatalf("wrote %d spans, want 2", len(spans))
			}
			if spans[0].Score == nil || *spans[0].Score != 0 || spans[1].Score == nil || *spans[1].Score != 0.875 {
				t.Errorf("line scores = %v, %v, want 0 and 0.875", spans[0].Score, spans[1].Score)
			}
			if got := text[spans[0].Range.Start:spans[0].Range.End]; got != "Viśvakoṣa" {
				t.Errorf("the first box reads %q", got)
			}
			if got := text[spans[1].Range.Start:spans[1].Range.End]; got != "ṭīkā follows" {
				t.Errorf("the second box reads %q", got)
			}
		})
	}
}

func createDocument(rows int) []Line {
	lines := make([]Line, 0, rows)
	for i := range rows {
		text := "the quick brown fox jumps over the lazy dog and keeps running far"
		switch i % 3 {
		case 0:
			text += " under-"
		case 1:
			text = "standing " + text
		}
		lines = append(lines, line(0, i*40, 600, i*40+20, text))
	}
	return lines
}

func BenchmarkAssemble(b *testing.B) {
	for _, rows := range []int{50, 200} {
		lines := createDocument(rows)
		b.Run(fmt.Sprintf("%d lines", rows), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				Assemble(lines)
			}
		})
	}
}

func createWordPage(rows int) []Line {
	words := strings.Fields("the quick brown fox jumps over the lazy dog and keeps running far")
	lines := make([]Line, 0, rows*len(words))
	for i := range rows {
		for j, word := range words {
			if i%3 == 0 && j == len(words)-1 {
				word += "-"
			}
			lines = append(lines, line(j*50, i*40, j*50+45, i*40+20, word))
		}
	}
	return lines
}

func BenchmarkAssembleWords(b *testing.B) {
	for _, rows := range []int{40, 120} {
		lines := createWordPage(rows)
		b.Run(fmt.Sprintf("%d lines", rows), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				Assemble(lines)
			}
		})
	}
}

func createRegions(n int) []Region {
	regions := make([]Region, 0, n)
	for i := range n {
		y := (i / 3) * 100
		rect := image.Rect(0, y, 400, y+80)
		switch i % 3 {
		case 1:
			rect = rect.Add(image.Pt(5, 3))
		case 2:
			rect = image.Rect(20, y+10, 200, y+50)
		}
		regions = append(regions, Region{
			Label: "text",
			Score: float32((i*7919)%101) / 100,
			Rect:  rect,
			Order: (i * 31) % n,
		})
	}
	return regions
}

func createRows(rows int) []Line {
	lines := make([]Line, 0, rows*3)
	for i := range rows * 3 {
		row, col := (i*7)%rows, (i*5)%3
		skew := (i % 4) - 1
		lines = append(lines, line(col*200, row*40+skew, col*200+190, row*40+20+skew, "word"))
	}
	return lines
}

func BenchmarkDistinct(b *testing.B) {
	for _, n := range []int{20, 100, 400} {
		regions := createRegions(n)
		scratch := make([]Region, n)
		b.Run(fmt.Sprintf("%d regions", n), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				copy(scratch, regions)
				Distinct(scratch, 0.6)
			}
		})
	}
}

func BenchmarkGroup(b *testing.B) {
	for _, rows := range []int{50, 200} {
		lines := createRows(rows)
		b.Run(fmt.Sprintf("%d rows", rows), func(b *testing.B) {
			b.ReportAllocs()
			for range b.N {
				Assemble(lines)
			}
		})
	}
}

func TestAHyphenIsTakenOutOnlyAfterALetter(t *testing.T) {
	var lines []Line
	for i, text := range []string{
		"under-", "-", "-", "a-", "  ", "- x", "Viśvakoṣa\u00ad", "‐", "word -", "x‑", "1-", "-", "ṇ‐", "end",
		"bad\xff-", "\xff-", "tail-",
	} {
		lines = append(lines, line(0, i*40, 600, i*40+20, text))
	}

	text, boxes := Assemble(lines)

	if want := "undera- x Viśvakoṣaword - x1- - ṇend bad\xff- \xff- tail-"; text != want {
		t.Errorf("assembled %q, want %q", text, want)
	}
	spans := make([]string, len(boxes))
	for i, box := range boxes {
		spans[i] = text[box.Range.Start:box.Range.End]
	}
	want := []string{"under", "", "", "a", "- x", "Viśvakoṣa", "", "word -", "x", "1-", "-", "ṇ", "end", "bad\xff-", "\xff-", "tail-"}
	if !slices.Equal(spans, want) {
		t.Errorf("the boxes read %q, want %q", spans, want)
	}
}

func TestAssembleDoesNotReorderItsInput(t *testing.T) {
	lines := []Line{line(60, 10, 100, 30, "words"), line(0, 50, 50, 70, "beneath"), line(0, 12, 50, 32, "two")}
	original := slices.Clone(lines)

	text, boxes := Assemble(lines)

	if text != "two words beneath" {
		t.Errorf("assembled %q, want the lines from the top and each from the left", text)
	}
	if len(boxes) != 3 || boxes[0].Rect != original[2].Box || boxes[1].Rect != original[0].Box || boxes[2].Rect != original[1].Box {
		t.Errorf("the boxes are %+v, want those of the words in the order of the text", boxes)
	}
	if !slices.Equal(lines, original) {
		t.Errorf("Assemble reordered its input to %+v", lines)
	}
}

func TestARegionIsDroppedOnlyWhenABetterOneCoversMoreThanTheLimit(t *testing.T) {
	better := Region{Label: "better", Score: 0.9, Rect: image.Rect(0, 0, 100, 100), Order: 1}
	for _, tc := range []struct {
		name string
		rect image.Rectangle
		want []string
	}{
		{"it shares six tenths of the area of both", image.Rect(25, 0, 125, 100), []string{"better", "worse"}},
		{"it shares more than six tenths", image.Rect(24, 0, 124, 100), []string{"better"}},
		{"nine tenths of it lie in the better one", image.Rect(-1, 10, 9, 20), []string{"better", "worse"}},
		{"all of it lies in the better one", image.Rect(0, 10, 10, 20), []string{"better"}},
		{"it touches the better one", image.Rect(100, 0, 200, 100), []string{"better", "worse"}},
		{"it is empty", image.Rect(10, 10, 10, 20), []string{"better", "worse"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Both have one place in the reading order, so the better one comes first.
			got := Distinct([]Region{{Label: "worse", Score: 0.5, Rect: tc.rect, Order: 1}, better}, 0.6)

			labels := make([]string, len(got))
			for i, region := range got {
				labels[i] = region.Label
			}
			if !slices.Equal(labels, tc.want) {
				t.Errorf("kept %v, want %v", labels, tc.want)
			}
		})
	}
}

func TestLayoutPureHelpers(t *testing.T) {
	l := &Layout{
		labels:  []string{"text", "doc_title"},
		minimum: 0.5,
		overlap: 0.5,
	}

	// Empty image returns nil without touching the ONNX session.
	regions, err := l.FindRegions(image.NewRGBA(image.Rectangle{}))
	if err != nil || regions != nil {
		t.Fatalf("FindRegions(empty) = %v, %v; want nil, nil", regions, err)
	}

	bounds := image.Rect(0, 0, 200, 300)
	data := []float32{
		// class out of range (negative)
		-1, 0.9, 10, 10, 50, 50, 0,
		// class out of range (>= len)
		5, 0.9, 10, 10, 50, 50, 1,
		// score below minimum
		0, 0.2, 10, 10, 50, 50, 2,
		// rect outside bounds (empty after intersect)
		0, 0.9, 250, 350, 300, 400, 3,
		// valid region with inverted coordinates (Canon normalizes it)
		1, 0.85, 100, 120, 20, 40, 7,
		// valid region clipped to bounds
		0, 0.75, 150, 200, 250, 350, 8,
	}
	got := l.collectRegions(data, bounds)
	if len(got) != 2 {
		t.Fatalf("collectRegions count = %d (%+v), want 2", len(got), got)
	}
	if got[0].Label != "doc_title" || got[0].Rect != image.Rect(20, 40, 100, 120) || got[0].Order != 7 {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Label != "text" || got[1].Rect != image.Rect(150, 200, 200, 300) || got[1].Order != 8 {
		t.Fatalf("got[1] = %+v", got[1])
	}

	// getPlanes scales and normalizes RGB into 3 contiguous planes and reuses buffers.
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}
	planes := l.getPlanes(img)
	planeSize := layoutSide * layoutSide
	if len(planes) != 3*planeSize {
		t.Fatalf("len(planes) = %d, want %d", len(planes), 3*planeSize)
	}
	if planes[0] != 1 || planes[planeSize] != 0 || planes[2*planeSize] != 0 {
		t.Fatalf("first pixel planes = (%v, %v, %v), want (1, 0, 0)", planes[0], planes[planeSize], planes[2*planeSize])
	}
	// Second call reuses already allocated buffers.
	planes2 := l.getPlanes(img)
	if len(planes2) != 3*planeSize {
		t.Fatalf("second len(planes) = %d, want %d", len(planes2), 3*planeSize)
	}

	names := getNames(map[string]*ort.Value{"a": nil, "b": nil})
	slices.Sort(names)
	if !slices.Equal(names, []string{"a", "b"}) {
		t.Fatalf("getNames = %v, want [a b]", names)
	}
}
