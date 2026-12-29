// Package transcriptjson is the JSON of the state a transcription that has not ended is kept in
// and of the selector that locates a segment of the transcript in its recording.
package transcriptjson

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
)

type state struct {
	MS           int    `json:"ms,omitempty"`
	SegmentCount int    `json:"segments,omitempty"`
	Failure      string `json:"failure,omitempty"`
}

// timeSelector locates a segment in a recording: T is [start, end] in seconds from the start of
// the recording (W3C Media Fragments).
type timeSelector struct {
	T []float64 `json:"t,omitempty"`
}

// Codec reads and writes the state of a transcription and the selector of a segment.
type Codec struct{}

// ParseState reads the bytes EncodeState wrote.
func (Codec) ParseState(raw []byte) (transcript.State, error) {
	var stored state
	if err := json.Unmarshal(raw, &stored); err != nil {
		return transcript.State{}, err
	}
	return transcript.State{MS: stored.MS, SegmentCount: stored.SegmentCount, Failure: stored.Failure}, nil
}

// EncodeState returns the bytes ParseState reads.
func (Codec) EncodeState(s transcript.State) ([]byte, error) {
	return json.Marshal(state{MS: s.MS, SegmentCount: s.SegmentCount, Failure: s.Failure})
}

// EncodeSelector returns the selector of the span between two milliseconds of the recording.
func (Codec) EncodeSelector(from, to int) (domain.Selector, error) {
	raw, err := json.Marshal(timeSelector{T: []float64{convertToSeconds(from), convertToSeconds(to)}})
	if err != nil {
		return "", fmt.Errorf("encode time selector: %w", err)
	}
	return domain.Selector(raw), nil
}

func convertToSeconds(ms int) float64 { return float64(ms) / 1000 }
