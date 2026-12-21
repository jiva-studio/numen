// Package transcriptjson is the JSON of the selector that locates a segment of a transcript in its recording, the
// one the media viewer seeks to.
package transcriptjson

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
)

// timeSelector locates a segment in a recording: T is [start, end] in seconds from the start of the recording
// (W3C Media Fragments).
type timeSelector struct {
	T []float64 `json:"t,omitempty"`
}

// Codec writes the selector of a segment.
type Codec struct{}

// EncodeSelector returns the selector of the span between two milliseconds of the recording.
func (Codec) EncodeSelector(from, to int) (domain.Selector, error) {
	raw, err := json.Marshal(timeSelector{T: []float64{convertToSeconds(from), convertToSeconds(to)}})
	if err != nil {
		return "", fmt.Errorf("encode time selector: %w", err)
	}
	return domain.Selector(raw), nil
}

func convertToSeconds(ms int) float64 { return float64(ms) / 1000 }
