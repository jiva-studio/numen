package recognition

import (
	"math"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
)

func TestTheTextOfARecordIsMadeOfSegmentsLocatedOnTheirPages(t *testing.T) {
	rec := &progress.Record{
		Pages: [][]progress.Part{
			{{Text: "first\n\n", Rects: [][4]float32{{0, 0.25, 1, 0.5}}, Section: "One"}},
			{{Text: "second\n\n", Rects: [][4]float32{{0.1, 0.2, 0.8, 0.9}}, Section: "Two"}},
		},
	}

	first, err := getTextSegments(progressjson.Codec{}, rec, 0)
	if err != nil || len(first) != 1 || first[0].Text != "first\n\n" || first[0].Heading != "One" ||
		string(first[0].Selector) != `{"page":1,"boxes":[[0,0.25,1,0.5]]}` {
		t.Fatalf("getTextSegments(0) = %+v, %v", first, err)
	}
	text, err := getText(progressjson.Codec{}, rec)
	if err != nil {
		t.Fatal(err)
	}
	all := text.GetSegments()
	if len(all) != 2 || string(all[1].Selector) != `{"page":2,"boxes":[[0.1,0.2,0.8,0.9]]}` {
		t.Fatalf("getText segments = %+v", all)
	}
}

func TestTheTextOfARecordFailsWhenASelectorCannotBeEncoded(t *testing.T) {
	rec := &progress.Record{Pages: [][]progress.Part{{{Text: "bad", Rects: [][4]float32{{float32(math.NaN()), 0, 1, 1}}}}}}
	if _, err := getTextSegments(progressjson.Codec{}, rec, 0); err == nil {
		t.Fatal("getTextSegments accepted a rect that is not a number")
	}
	if _, err := getText(progressjson.Codec{}, rec); err == nil {
		t.Fatal("getText accepted a rect that is not a number")
	}
}
