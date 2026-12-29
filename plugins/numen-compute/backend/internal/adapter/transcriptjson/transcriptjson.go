// Package transcriptjson is the JSON of the selector that locates a segment of a transcript in its recording, the
// one the media viewer seeks to, and of an answer of the server in the plugin's folder.
package transcriptjson

import (
	"encoding/json"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/transcript"
)

// timeSelector locates a segment in a recording: T is [start, end] in seconds from the start of the recording
// (W3C Media Fragments).
type timeSelector struct {
	T []float64 `json:"t,omitempty"`
}

type storedCue struct {
	Text string `json:"text"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// Codec reads and writes the selector of a segment and an answer of the server.
type Codec struct{}

// ParseAnswer returns the cues of an answer.
func (Codec) ParseAnswer(raw []byte) ([]transcript.Cue, error) {
	var stored []storedCue
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fmt.Errorf("parse the answer: %w", err)
	}
	cues := make([]transcript.Cue, 0, len(stored))
	for _, one := range stored {
		cues = append(cues, transcript.Cue(one))
	}
	return cues, nil
}

// EncodeAnswer returns the file of an answer.
func (Codec) EncodeAnswer(cues []transcript.Cue) ([]byte, error) {
	stored := make([]storedCue, 0, len(cues))
	for _, cue := range cues {
		stored = append(stored, storedCue(cue))
	}
	return json.Marshal(stored)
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
