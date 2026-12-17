// Package transcribefile transcribes a whole recording with the open model and returns its cues at once, for a
// plugin that asks this one to transcribe a recording through a connection.
package transcribefile

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
)

var (
	// ErrNoModel is a model that could not be opened.
	ErrNoModel = errors.New("the model cannot be opened")
	// ErrUnreadable is a recording the model cannot open.
	ErrUnreadable = errors.New("the recording cannot be read")
	// ErrTooLong is a recording longer than the limit of the request.
	ErrTooLong = errors.New("the recording is longer than the limit")
)

// OpenModel is the model of the settings, opened at its first use.
type OpenModel func(ctx context.Context) (ports.Recognizer, error)

// Heard is the cues of a recording, in its order, and how long the recording is in milliseconds.
type Heard struct {
	Cues     []transcript.Cue
	Duration int
}

// Transcriber transcribes whole recordings with the model open returns.
type Transcriber struct {
	open OpenModel
}

// New returns a Transcriber over the model open returns.
func New(open OpenModel) *Transcriber {
	return &Transcriber{open: open}
}

// TranscribeFile returns the cues of the recording raw. A recording longer than maxMs
// milliseconds is ErrTooLong; a maxMs of zero is no limit.
func (t *Transcriber) TranscribeFile(ctx context.Context, raw []byte, maxMs int64) (heard Heard, err error) {
	model, err := t.open(ctx)
	if err != nil {
		return Heard{}, fmt.Errorf("%w: %w", ErrNoModel, err)
	}
	recording, err := model.Open(ctx, raw)
	if err != nil {
		return Heard{}, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer func() { err = errors.Join(err, recording.Close()) }()
	duration := recording.GetDuration()
	if maxMs > 0 && int64(duration) > maxMs {
		return Heard{}, fmt.Errorf("%w: %d ms of %d ms", ErrTooLong, duration, maxMs)
	}
	segments, err := recording.GetSegments(ctx, 0, 0)
	if err != nil {
		return Heard{}, err
	}
	cues := make([]transcript.Cue, 0, len(segments))
	for _, audio := range segments {
		words, err := model.Transcribe(ctx, audio)
		if err != nil {
			return Heard{}, fmt.Errorf("transcribe at %s: %w", transcript.FormatTimestamp(audio.From), err)
		}
		cues = append(cues, transcript.Cue{Text: words, From: audio.From, To: audio.To})
	}
	return Heard{Cues: cues, Duration: duration}, nil
}
