package textfile_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"
	"github.com/jiva-studio/numen/libs/shared/note/textfile"
)

func TestEncodeWritesOneSegmentPerLine(t *testing.T) {
	raw, err := textfile.Encode([]domain.TextSegment{
		{Text: "Good morning.\n", Selector: `{"t":[0,1.5]}`},
		{Text: "Chapter", Heading: "One"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := `{"text":"Good morning.\n","selector":{"t":[0,1.5]}}` + "\n" + `{"text":"Chapter","heading":"One"}` + "\n"
	if string(raw) != want {
		t.Fatalf("encoded\n%s\nwant\n%s", raw, want)
	}
}

func TestDecodeReadsWhatEncodeWrote(t *testing.T) {
	segments := []domain.TextSegment{
		{Text: "first ", Heading: "Intro", Selector: `{"page":1,"boxes":[[0.1,0.2,0.3,0.4]]}`},
		{Text: "second"},
	}
	raw, err := textfile.Encode(segments)
	if err != nil {
		t.Fatal(err)
	}
	got, err := textfile.Decode(append(raw, '\n'))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, segments) {
		t.Fatalf("decoded %+v, want %+v", got, segments)
	}
}

func TestLineConfidenceDistinguishesZeroFromAnAbsentScore(t *testing.T) {
	segments := []domain.TextSegment{
		{Text: "年 ", Selector: `{"page":1}`, LineConfidence: &domain.LineConfidence{Length: len("年"), Score: 0}},
		{Text: "1986\n\n", LineConfidence: &domain.LineConfidence{Length: 4, Score: 0.875}},
		{Text: "no score"},
	}
	raw, err := textfile.Encode(segments)
	if err != nil {
		t.Fatal(err)
	}
	got, err := textfile.Decode(raw)
	if err != nil || !reflect.DeepEqual(got, segments) {
		t.Fatalf("decoded %+v, error = %v, want %+v", got, err, segments)
	}
}

func TestTextFileRejectsInvalidLineConfidence(t *testing.T) {
	for _, c := range []domain.LineConfidence{{Length: 0}, {Length: 1}, {Length: 4}, {Length: 3, Score: -1}, {Length: 3, Score: 2}} {
		if _, err := textfile.Encode([]domain.TextSegment{{Text: "年", LineConfidence: &c}}); !errors.Is(err, textfile.ErrInvalidConfidence) {
			t.Errorf("encoding %+v: %v", c, err)
		}
	}
	raw := []byte(`{"text":"年","lineConfidence":{"length":1,"score":0}}`)
	if _, err := textfile.Decode(raw); !errors.Is(err, textfile.ErrInvalidConfidence) {
		t.Errorf("decoding an incomplete rune: %v", err)
	}
}

func TestEncodeRejectsASelectorThatIsNotJSON(t *testing.T) {
	_, err := textfile.Encode([]domain.TextSegment{{Text: "a", Selector: "page 3"}})
	if !errors.Is(err, textfile.ErrInvalidSelector) {
		t.Fatalf("got %v, want ErrInvalidSelector", err)
	}
}

func TestDecodeRejectsALineThatIsNotJSON(t *testing.T) {
	_, err := textfile.Decode([]byte("{\"text\":\"a\"}\n\nWEBVTT\n"))
	if err == nil {
		t.Fatal("a WebVTT line was read as a segment")
	}
	if !strings.Contains(err.Error(), "line 3:") {
		t.Fatalf("got %v, want line 3 reported", err)
	}
	if !errors.As(err, new(*json.SyntaxError)) {
		t.Fatalf("got %v, want wrapped *json.SyntaxError", err)
	}
}

func TestDecodeHandlesBlankLinesSelectorsAndLargeLines(t *testing.T) {
	large := strings.Repeat("x", 70000)
	input := "\n{\"text\":\"" + large + "\",\"selector\":1}\n{\"text\":\"b\",\"selector\":null}"
	got, err := textfile.Decode([]byte(input))
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.TextSegment{
		{Text: large, Selector: "1"},
		{Text: "b", Selector: ""},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}

	singleLargeNoNewline := []byte("{\"text\":\"" + large + "\"}")
	gotSingle, err := textfile.Decode(singleLargeNoNewline)
	if err != nil {
		t.Fatal(err)
	}
	if len(gotSingle) != 1 || gotSingle[0].Text != large {
		t.Fatalf("got %+v", gotSingle)
	}
}
