package selector_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/domain/numbered"
	"github.com/jiva-studio/numen/plugins/tools-proofreading/backend/internal/adapter/selector"
)

func TestTheSelectorsOfSegmentsAreReadAndJoined(t *testing.T) {
	codec := selector.Codec{}
	if numbered.IsTimed(codec, nil) {
		t.Error("empty segments reported timed")
	}
	if numbered.IsTimed(codec, []domain.TextSegment{{Selector: "{bad"}}) {
		t.Error("invalid selector reported timed")
	}
	if numbered.IsTimed(codec, []domain.TextSegment{{Selector: `{"t":[1]}`}}) {
		t.Error("single-timestamp selector reported timed")
	}
	if !numbered.IsTimed(codec, []domain.TextSegment{{Selector: `{"t":[1,2]}`}}) {
		t.Error("two-timestamp selector not reported timed")
	}
	if sel, err := codec.Read(""); err != nil || sel.Page != 0 {
		t.Errorf("Read empty = %+v, %v", sel, err)
	}

	parts := []domain.TextSegment{
		{Text: "  first ", Heading: "H1", Selector: "{bad"},
		{Text: " second\n", Selector: `{"page":1,"boxes":[[0.1,0.2,0.3,0.4]]}`},
		{Text: "third\n", Selector: `{"page":1,"boxes":[[0.5,0.6,0.7,0.8]]}`},
		{Text: "fourth\n", Selector: `{"page":2,"boxes":[[0.9,0.9,1.0,1.0]]}`},
	}
	lines := numbered.ReadLines(parts)
	pages := numbered.ReadPages(codec, parts, lines)
	if len(pages) != 3 || pages[0].Number != 0 || pages[1].Number != 1 || len(pages[1].Lines) != 2 || pages[2].Number != 2 {
		t.Errorf("ReadPages = %+v", pages)
	}

	applied := numbered.ApplyCorrections(codec, parts, []numbered.Line{
		{Number: 1, Last: 2, Text: "joined with bad first selector"},
		{Number: 3, Last: 9, Text: "joined across pages"},
	})
	if len(applied) != 2 || applied[0].Selector != "{bad" || applied[0].Text != "  joined with bad first selector\n" {
		t.Errorf("applied[0] = %+v", applied[0])
	}
	if applied[1].Selector != `{"page":1,"boxes":[[0.5,0.6,0.7,0.8]]}` {
		t.Errorf("applied[1] selector = %q", applied[1].Selector)
	}

	laterParts := []domain.TextSegment{
		{Selector: `{"t":[1,2],"page":1,"boxes":[[0.1,0.1,0.2,0.2]]}`},
		{Selector: "{bad"},
		{Selector: `{"t":[2,5],"page":1,"boxes":[[0.3,0.3,0.4,0.4]]}`},
	}
	joinedWithBadLater := numbered.ApplyCorrections(codec, laterParts, []numbered.Line{{Number: 1, Last: 3, Text: "all"}})[0].Selector
	if joinedWithBadLater != `{"t":[1,5],"page":1,"boxes":[[0.1,0.1,0.2,0.2],[0.3,0.3,0.4,0.4]]}` {
		t.Errorf("joinedWithBadLater = %q", joinedWithBadLater)
	}
}

func TestASelectorIsWrittenAsTheKeysItHolds(t *testing.T) {
	codec := selector.Codec{}

	raw, err := codec.Write(numbered.Selector{Page: 2, Boxes: [][4]float32{{0.5, 0.25, 0.75, 0.5}}})
	if err != nil {
		t.Fatal(err)
	}
	if raw != `{"page":2,"boxes":[[0.5,0.25,0.75,0.5]]}` {
		t.Errorf("Write = %q", raw)
	}
}
