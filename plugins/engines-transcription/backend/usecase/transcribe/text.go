package transcribe

import (
	"strings"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
)

// getSegments is the cues as segments of a text version, one cue to a line, each selecting its span
// of the recording. A cue carrying no words is not written: a timing over nothing is a moment the
// recording never had.
func getSegments(format TextFormat, cues []transcript.Cue) ([]domain.TextSegment, error) {
	out := make([]domain.TextSegment, 0, len(cues))
	for _, cue := range cues {
		text := strings.TrimSpace(cue.Text)
		if text == "" {
			continue
		}
		selector, err := format.EncodeSelector(cue.From, cue.To)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.TextSegment{Text: text + "\n", Heading: "", Selector: selector})
	}
	return out, nil
}
