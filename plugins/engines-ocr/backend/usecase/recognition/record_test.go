package recognition

import (
	"encoding/json"
	"errors"
	"image"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/scan"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/testsupport"
)

func TestNewPageSplitsBlocksByBox(t *testing.T) {
	bounds := image.Rect(0, 0, 100, 200)
	blocks := []scan.Block{
		{Text: "Chapter One", IsHeading: true, Boxes: []scan.Box{{Rect: image.Rect(10, 0, 90, 20), Range: scan.ByteRange{End: 11}}}},
		{Text: ""},
		{Text: "first line second line", Boxes: []scan.Box{
			{Rect: image.Rect(0, 100, 100, 150), Range: scan.ByteRange{Start: 11, End: 22}},
			{Rect: image.Rect(0, 50, 100, 100), Range: scan.ByteRange{Start: 0, End: 10}},
		}},
		{Text: "a caption nothing placed"},
	}

	parts := newPage(bounds, blocks)

	var joined strings.Builder
	for _, one := range parts {
		joined.WriteString(one.Text)
	}
	if want := "Chapter One\n\nfirst line second line\n\na caption nothing placed\n\n"; joined.String() != want {
		t.Fatalf("the page reads %q, want %q", joined.String(), want)
	}
	if len(parts) != 4 || parts[0].Section != "Chapter One" || parts[1].Section != "" {
		t.Fatalf("parts %+v, want the heading to open a section and each line a part", parts)
	}
	if parts[1].Text != "first line " || parts[1].Rects[0] != [4]float32{0, 0.25, 1, 0.5} {
		t.Errorf("the first line is %+v, want it in the box that begins it", parts[1])
	}
	if parts[2].Rects[0] != [4]float32{0, 0.5, 1, 0.75} || len(parts[3].Rects) != 0 {
		t.Errorf("the second line is %+v and the caption %+v", parts[2], parts[3])
	}
}

func TestLineConfidenceSurvivesResumingRecognition(t *testing.T) {
	zero, score := float32(0), float32(0.875)
	block := scan.Block{Text: "年末 1986", Boxes: []scan.Box{
		{Rect: image.Rect(0, 0, 50, 25), Range: scan.ByteRange{Start: 0, End: len("年末")}, Score: &zero},
		{Rect: image.Rect(0, 25, 50, 50), Range: scan.ByteRange{Start: len("年末 "), End: len("年末 1986")}, Score: &score},
	}}
	parts := newPage(image.Rect(0, 0, 100, 100), []scan.Block{block})
	codec := progressjson.Codec{}
	raw, err := codec.EncodeRecord(&progress.Record{PageCount: 2, Pages: [][]progress.Part{parts}})
	if err != nil {
		t.Fatal(err)
	}
	rec, err := codec.ParseRecord(raw)
	if err != nil {
		t.Fatal(err)
	}
	text, err := getText(codec, rec)
	if err != nil {
		t.Fatal(err)
	}
	segments := text.GetSegments()
	if len(segments) != 2 || segments[0].Text != "年末 " || segments[1].Text != "1986\n\n" {
		t.Fatalf("segments = %+v", segments)
	}
	for i, want := range []struct {
		length int
		score  float32
	}{{len("年末"), 0}, {len("1986"), 0.875}} {
		line := segments[i].LineConfidence
		if line == nil || line.Length != want.length || line.Score != want.score || segments[i].Selector == "" {
			t.Errorf("segment %d confidence = %+v, selector = %q", i, line, segments[i].Selector)
		}
	}
}

func TestABlockIsSplitWhereItsBoxesBegin(t *testing.T) {
	bounds := image.Rect(0, 0, 100, 100)
	top, bottom := image.Rect(0, 20, 50, 40), image.Rect(0, 40, 50, 80)
	for _, tc := range []struct {
		name  string
		boxes []scan.Box
		want  []string
		rects [][4]float32
	}{
		{"two boxes begin at one byte", []scan.Box{
			{Rect: image.Rect(0, 0, 10, 10), Range: scan.ByteRange{Start: 0, End: 0}},
			{Rect: top, Range: scan.ByteRange{Start: 0, End: 3}}, {Rect: bottom, Range: scan.ByteRange{Start: 3, End: 6}},
		}, []string{"abc", "def"}, [][4]float32{{0, 0.2, 0.5, 0.4}, {0, 0.4, 0.5, 0.8}}},
		{"the first box begins inside the text", []scan.Box{
			{Rect: top, Range: scan.ByteRange{Start: 2, End: 4}}, {Rect: bottom, Range: scan.ByteRange{Start: 4, End: 6}},
		}, []string{"abcd", "ef"}, [][4]float32{{0, 0.2, 0.5, 0.4}, {0, 0.4, 0.5, 0.8}}},
		{"the boxes begin before the text", []scan.Box{
			{Rect: top, Range: scan.ByteRange{Start: -5, End: 0}}, {Rect: bottom, Range: scan.ByteRange{Start: -1, End: 6}},
		}, []string{"abcdef"}, [][4]float32{{0, 0.4, 0.5, 0.8}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			parts := newBlockParts(bounds, scan.Block{Text: "abcdef", Boxes: tc.boxes})

			got, rects := make([]string, len(parts)), make([][4]float32, 0, len(parts))
			for i, part := range parts {
				got[i] = part.Text
				rects = append(rects, part.Rects...)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("the parts read %q, want %q", got, tc.want)
			}
			if !slices.Equal(rects, tc.rects) {
				t.Errorf("the parts lie in %v, want in %v", rects, tc.rects)
			}
		})
	}
}

func TestGetFractionsOfAPage(t *testing.T) {
	for _, tc := range []struct {
		page, rect image.Rectangle
		want       [4]float32
	}{
		{image.Rect(0, 0, 1, 2), image.Rect(0, 0, 1, 2), [4]float32{0, 0, 1, 1}},
		{image.Rect(0, 0, 2, 1), image.Rect(0, 0, 2, 1), [4]float32{0, 0, 1, 1}},
		{image.Rect(10, 20, 110, 220), image.Rect(35, 70, 85, 170), [4]float32{0.25, 0.25, 0.75, 0.75}},
		{image.Rectangle{Max: image.Pt(0, 10)}, image.Rect(0, 0, 5, 5), [4]float32{}},
		{image.Rectangle{Max: image.Pt(10, 0)}, image.Rect(0, 0, 5, 5), [4]float32{}},
		{image.Rectangle{Min: image.Pt(5, 0), Max: image.Pt(2, 10)}, image.Rect(0, 0, 5, 5), [4]float32{}},
		{image.Rectangle{Min: image.Pt(0, 5), Max: image.Pt(10, 2)}, image.Rect(0, 0, 5, 5), [4]float32{}},
	} {
		if got := getFractions(tc.page, tc.rect); got != tc.want {
			t.Errorf("getFractions(%v, %v) = %v, want %v", tc.page, tc.rect, got, tc.want)
		}
	}
}

func TestARecordThatIsNotJSONIsAnError(t *testing.T) {
	folder := testsupport.NewSpace("Physics").Folder
	folder.SetFile(getBookRecordName(), "{invalid-json")

	var syntaxErr *json.SyntaxError
	if rec, err := readRecord(t.Context(), folder, progressjson.Codec{}, book); rec != nil || !errors.As(err, &syntaxErr) {
		t.Errorf("readRecord = %+v, %v, want a syntax error", rec, err)
	}
}

func TestARecordWithABoxThatIsNoNumberIsNotSaved(t *testing.T) {
	folder := testsupport.NewSpace("Physics").Folder
	rec := newPartialRecord()
	rec.Pages[0][0].Rects = [][4]float32{{float32(math.NaN()), 0, 1, 1}}

	var unsupported *json.UnsupportedValueError
	if err := writeRecord(t.Context(), folder, progressjson.Codec{}, rec); !errors.As(err, &unsupported) {
		t.Errorf("writeRecord = %v, want an unsupported value", err)
	}
	if _, err := putVersion(t.Context(), reach{store: folder, format: progressjson.Codec{}}, rec, 1); err == nil {
		t.Error("the version of the record was put")
	}
	if names := folder.ListNames(); len(names) != 0 {
		t.Errorf("the folder holds %v, want nothing", names)
	}
}
