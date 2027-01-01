package kitpdf_test

import (
	"bytes"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapter/kitpdf"
)

const pointsPerMM = 72.0 / 25.4

var (
	ruleLine      = regexp.MustCompile(`([\d.]+) ([\d.]+) m ([\d.]+) ([\d.]+) l S`)
	filledRect    = regexp.MustCompile(`([\d.]+) ([\d.]+) ([\d.]+) (-[\d.]+) re f`)
	logoPlacement = regexp.MustCompile(`q ([\d.]+) 0 0 ([\d.]+) ([\d.]+) ([\d.]+) cm /I\S+ Do Q`)
)

func TestRender_RecordsTheKitDateAndA4PageSize(t *testing.T) {
	t.Parallel()
	kit := getSampleKit()
	content, err := kitpdf.Render(kit)
	if err != nil {
		t.Fatal(err)
	}
	stamp := kit.CreatedAt.Format("20060102150405")
	for _, field := range []string{
		"/MediaBox [0 0 595.28 841.89]",
		"/CreationDate (D:" + stamp + ")",
		"/ModDate (D:" + stamp + ")",
		"/Title (" + getPDFText("Numen recovery kit") + ")",
		"/Creator (" + getPDFText("Numen") + ")",
	} {
		if !bytes.Contains(content, []byte(field)) {
			t.Errorf("missing PDF field %q", field)
		}
	}
}

func getPDFText(text string) string {
	var encoded strings.Builder
	encoded.WriteString("\xfe\xff")
	for _, unit := range utf16.Encode([]rune(text)) {
		encoded.WriteByte(byte(unit >> 8))
		encoded.WriteByte(byte(unit & 0xff))
	}
	return encoded.String()
}

func TestRender_AlignsEachNumberWithItsWord(t *testing.T) {
	t.Parallel()
	kit := getSampleKit()
	content, err := kitpdf.Render(kit)
	if err != nil {
		t.Fatal(err)
	}
	for i, page := range readTexts(t, content) {
		words := kit.Sheets[i].Words
		first := slices.IndexFunc(page, func(text shownText) bool { return text.text == words[0] })
		if first < 1 || len(page) < first+2*len(words)-1 {
			t.Fatalf("sheet %d has no complete numbered grid", i+1)
		}
		for n, word := range words {
			number, entry := page[first+2*n-1], page[first+2*n]
			if number.text != strconv.Itoa(n+1) || entry.text != word {
				t.Fatalf("sheet %d, row %d: got %q and %q", i+1, n+1, number.text, entry.text)
			}
			left := 20 + float64(n/11)*170/3
			baseline := 159 + float64(n%11)*8 + 3.3/pointsPerMM
			requirePosition(t, entry, left+10, baseline)
			if number.y != entry.y || number.x/pointsPerMM < left || number.x/pointsPerMM >= left+7 {
				t.Fatalf("sheet %d, number %d is outside its column or off its baseline", i+1, n+1)
			}
		}
	}
}

func requirePosition(t *testing.T, text shownText, left, top float64) {
	t.Helper()
	x, y := text.x/pointsPerMM, 297-text.y/pointsPerMM
	if math.Abs(x-left) > 0.01 || math.Abs(y-top) > 0.01 {
		t.Errorf("%q at (%.2f, %.2f) mm, want (%.2f, %.2f)", text.text, x, y, left, top)
	}
}

func TestRender_PlacesTheHeadingsAndInstructionsOnEachSheet(t *testing.T) {
	t.Parallel()
	content, err := kitpdf.Render(getSampleKit())
	if err != nil {
		t.Fatal(err)
	}
	for i, page := range readTexts(t, content) {
		number := strconv.Itoa(i + 1)
		for _, heading := range []struct {
			text      string
			left, top float64
		}{
			{"Numen", 35, 30},
			{"Restore by scanning", 24, 68.6},
			{"Restore by typing", 111, 68.6},
			{"QR CODE OF SHEET " + number, 20 + 170.0/3, 104 + 2.4/pointsPerMM},
			{"THE 33 WORDS OF SHEET " + number, 20, 152},
			{"numen.md", 20, 275},
		} {
			index := slices.IndexFunc(page, func(text shownText) bool { return text.text == heading.text })
			if index < 0 {
				t.Fatalf("missing %q", heading.text)
			}
			requirePosition(t, page[index], heading.left, heading.top)
		}
		var steps []string
		for _, text := range page {
			if text.text == "1." || text.text == "2." || text.text == "3." {
				left := 24.0
				if len(steps) >= 3 {
					left = 111
				}
				if math.Abs(text.x/pointsPerMM-left) > 0.01 {
					t.Errorf("sheet %d: step %q starts outside its instruction column", i+1, text.text)
				}
				steps = append(steps, text.text)
			}
		}
		if !slices.Equal(steps, []string{"1.", "2.", "3.", "1.", "2.", "3."}) {
			t.Errorf("sheet %d has steps %v", i+1, steps)
		}
	}
}

func TestRender_DrawsTheLogoAndRulesInsideThePrintMargins(t *testing.T) {
	t.Parallel()
	content, err := kitpdf.Render(getSampleKit())
	if err != nil {
		t.Fatal(err)
	}
	for i, page := range readPageStreams(t, content) {
		logo := logoPlacement.FindSubmatch(page)
		if logo == nil {
			t.Fatalf("sheet %d has no logo", i+1)
		}
		requireDimensions(t, logo, 12, 12, 20, 297-20.7-12)
		lines := ruleLine.FindAllSubmatch(page, -1)
		if len(lines) != 35 {
			t.Fatalf("sheet %d has %d rules, want 35", i+1, len(lines))
		}
		requireDimensions(t, lines[0], 20, 297-34, 190, 297-34)
		for n, line := range lines[1:34] {
			left := 20 + float64(n/11)*170/3
			y := 297 - 155 - float64(n%11+1)*8
			requireDimensions(t, line, left, y, left+170.0/3-5, y)
		}
		requireDimensions(t, lines[34], 20, 297-270, 190, 297-270)
		if !bytes.Contains(page, []byte("0.733 G\n0.28 w")) || !bytes.Contains(page, []byte("0.000 G\n1.42 w")) {
			t.Errorf("sheet %d is missing the light grid or the heavy header rule", i+1)
		}
	}
}

func requireDimensions(t *testing.T, match [][]byte, want ...float64) {
	t.Helper()
	for i, expected := range want {
		value := readMM(t, match[i+1])
		if math.Abs(value-expected) > 0.01 {
			t.Fatalf("PDF command %q: dimension %d is %.3f mm, want %.3f", match[0], i+1, value, expected)
		}
	}
}

func TestRender_KeepsTheQRInsideItsSquare(t *testing.T) {
	t.Parallel()
	content, err := kitpdf.Render(getSampleKit())
	if err != nil {
		t.Fatal(err)
	}
	for i, page := range readPageStreams(t, content) {
		rects := filledRect.FindAllSubmatch(page, -1)
		if len(rects) == 0 {
			t.Fatalf("sheet %d has no black QR modules", i+1)
		}
		left, top, right, bottom := 60.0, 142.0, 20.0, 102.0
		for _, rect := range rects {
			x, y := readMM(t, rect[1]), 297-readMM(t, rect[2])
			w, h := readMM(t, rect[3]), -readMM(t, rect[4])
			left, top = min(left, x), min(top, y)
			right, bottom = max(right, x+w), max(bottom, y+h)
		}
		if math.Abs(left-20) > 0.01 || math.Abs(top-102) > 0.01 || right > 60.01 || bottom > 142.01 {
			t.Errorf("sheet %d: QR bounds (%.2f, %.2f) to (%.2f, %.2f) mm", i+1, left, top, right, bottom)
		}
	}
}

func readMM(t *testing.T, value []byte) float64 {
	t.Helper()
	points, err := strconv.ParseFloat(string(value), 64)
	if err != nil {
		t.Fatal(err)
	}
	return points / pointsPerMM
}
