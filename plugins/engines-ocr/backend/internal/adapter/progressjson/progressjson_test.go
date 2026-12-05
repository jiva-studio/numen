package progressjson_test

import (
	"encoding/json"
	"errors"
	"math"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/domain/progress"
	"github.com/jiva-studio/numen/plugins/engines-ocr/backend/internal/adapter/progressjson"
)

func TestParseRecordReadsWhatEncodeRecordEncoded(t *testing.T) {
	want := &progress.Record{
		Path: "books/scan.pdf", InputHash: "h1", Recipe: "r1", PageCount: 2, Failure: "page 2 cannot be drawn",
		Pages: [][]progress.Part{
			{{Text: "first\n\n", Rects: [][4]float32{{0, 0.25, 1, 0.5}}, Section: "One"}},
			{{Text: "second\n\n", Rects: [][4]float32{{0.1, 0.2, 0.8, 0.9}}, Section: "Two"}},
		},
	}

	raw, err := progressjson.Codec{}.EncodeRecord(want)
	if err != nil {
		t.Fatal(err)
	}
	got, err := progressjson.Codec{}.ParseRecord(raw)
	if err != nil {
		t.Fatal(err)
	}

	if got.Path != want.Path || got.Failure != want.Failure || got.PageCount != 2 || got.Pages[0][0].Section != "One" || got.Pages[1][0].Rects[0] != want.Pages[1][0].Rects[0] {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestARecordKeepsTheNamesOfItsKeys(t *testing.T) {
	raw, err := progressjson.Codec{}.EncodeRecord(&progress.Record{
		Path: "a.pdf", InputHash: "h", Recipe: "r", PageCount: 1,
		Pages: [][]progress.Part{{{Text: "t", Rects: [][4]float32{{0, 0, 1, 1}}, Section: "s"}}},
	})
	if err != nil {
		t.Fatal(err)
	}

	const want = `{"path":"a.pdf","inputHash":"h","recipe":"r","pageCount":1,"pages":[[{"text":"t","rects":[[0,0,1,1]],"section":"s"}]]}`
	if string(raw) != want {
		t.Errorf("record = %s, want %s", raw, want)
	}
}

func TestParseRecordRefusesInvalidJSON(t *testing.T) {
	var syntax *json.SyntaxError
	if _, err := (progressjson.Codec{}).ParseRecord([]byte("{invalid-json")); !errors.As(err, &syntax) {
		t.Fatalf("ParseRecord = %v, want *json.SyntaxError", err)
	}
}

func TestEncodeRecordRefusesARectThatIsNotANumber(t *testing.T) {
	rec := &progress.Record{Pages: [][]progress.Part{{{Text: "bad", Rects: [][4]float32{{float32(math.NaN()), 0, 1, 1}}}}}}
	var unsupported *json.UnsupportedValueError
	if _, err := (progressjson.Codec{}).EncodeRecord(rec); !errors.As(err, &unsupported) {
		t.Fatalf("EncodeRecord = %v, want *json.UnsupportedValueError", err)
	}
}

func TestSelectorCountsPagesFromOne(t *testing.T) {
	got, err := progressjson.Codec{}.EncodeSelector(1, [][4]float32{{0.1, 0.2, 0.8, 0.9}})
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != `{"page":2,"boxes":[[0.1,0.2,0.8,0.9]]}` {
		t.Errorf("selector = %s", got)
	}
}

func TestEncodeSelectorRefusesARectThatIsNotANumber(t *testing.T) {
	var unsupported *json.UnsupportedValueError
	if _, err := (progressjson.Codec{}).EncodeSelector(0, [][4]float32{{float32(math.NaN()), 0, 1, 1}}); !errors.As(err, &unsupported) {
		t.Fatalf("EncodeSelector = %v, want *json.UnsupportedValueError", err)
	}
}
