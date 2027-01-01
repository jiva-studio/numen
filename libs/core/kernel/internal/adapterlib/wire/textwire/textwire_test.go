package textwire_test

import (
	"testing"

	"github.com/jiva-studio/numen/libs/shared/note/domain"

	"github.com/jiva-studio/numen/libs/core/kernel/internal/adapterlib/wire/textwire"
)

func TestWriteSegmentsCarriesTextHeadingAndSelector(t *testing.T) {
	got := textwire.WriteSegments([]domain.TextSegment{
		{Text: "one ", Heading: "Intro", Selector: `{"page":3,"boxes":[[0.1,0.2,0.3,0.4]]}`},
		{Text: "two", Selector: `{"t":[1.5,3]}`},
	})
	if len(got) != 2 || got[0].GetText() != "one " || got[0].GetHeading() != "Intro" || got[0].GetSelector() != `{"page":3,"boxes":[[0.1,0.2,0.3,0.4]]}` || got[1].GetText() != "two" {
		t.Fatalf("got %+v", got)
	}
}

func TestSegmentsRoundTripAnExplicitZeroScore(t *testing.T) {
	segments := []domain.TextSegment{
		{Text: "one ", LineConfidence: &domain.LineConfidence{Length: 3, Score: 0}},
		{Text: "two"},
	}
	got := textwire.ReadSegments(textwire.WriteSegments(segments))
	if len(got) != 2 || got[0].LineConfidence == nil || *got[0].LineConfidence != *segments[0].LineConfidence || got[1].LineConfidence != nil {
		t.Errorf("round trip = %+v", got)
	}
}

func TestWriteVersionCarriesTheSourceKindAndPartialState(t *testing.T) {
	got := textwire.WriteVersion(domain.TextVersion{
		Path: "a.mp3", PluginID: "p.x", Key: "k", Source: "q.y/s", Kind: "transcript", InputHash: "s", TextHash: "h", IsPartial: true,
	})
	if got.GetId() != "p.x/k" || got.GetSourceVersionId() != "q.y/s" || got.GetKind() != "transcript" || !got.GetIsPartial() {
		t.Fatalf("got %+v", got)
	}
}
