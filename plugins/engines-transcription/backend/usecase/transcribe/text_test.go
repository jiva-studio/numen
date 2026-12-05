package transcribe

import (
	"slices"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/transcriptjson"
)

func TestCuesBecomeSegmentsWithTheirSpanInSeconds(t *testing.T) {
	segments, err := getSegments(transcriptjson.Codec{}, []transcript.Cue{
		{Text: "Good morning.", From: 1500, To: 4200},
		{Text: "   ", From: 4200, To: 5000},
		{Text: "The river is high.", From: 5000, To: 9100},
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []domain.TextSegment{
		{Text: "Good morning.\n", Selector: `{"t":[1.5,4.2]}`},
		{Text: "The river is high.\n", Selector: `{"t":[5,9.1]}`},
	}
	if !slices.Equal(segments, want) {
		t.Fatalf("got %+v, want %+v", segments, want)
	}
}
