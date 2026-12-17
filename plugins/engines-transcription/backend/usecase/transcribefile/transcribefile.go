// Package transcribefile transcribes a whole recording with the open model and writes its cues as
// they are transcribed, for a plugin that asks this one to transcribe a recording through a connection.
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

// Heard is how long a recording is in milliseconds and the cues transcribed since the Heard before, in the
// order of the recording.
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

// TranscribeFile transcribes the recording raw and calls write with what it transcribes: first the length of the
// recording with no cue, once the recording is open, then each cue. It returns the length. A recording
// longer than maxMs milliseconds is ErrTooLong; a maxMs of zero is no limit. An error of write ends the
// transcription with that error.
func (t *Transcriber) TranscribeFile(ctx context.Context, raw []byte, maxMs int64, write func(Heard) error) (duration int, err error) {
	model, err := t.open(ctx)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrNoModel, err)
	}
	recording, err := model.Open(ctx, raw)
	if err != nil {
		return 0, fmt.Errorf("%w: %w", ErrUnreadable, err)
	}
	defer func() { err = errors.Join(err, recording.Close()) }()
	duration = recording.GetDuration()
	if maxMs > 0 && int64(duration) > maxMs {
		return 0, fmt.Errorf("%w: %d ms of %d ms", ErrTooLong, duration, maxMs)
	}
	if err := write(Heard{Cues: nil, Duration: duration}); err != nil {
		return 0, err
	}
	segments, err := recording.GetSegments(ctx, 0, 0)
	if err != nil {
		return 0, err
	}
	for _, audio := range segments {
		words, err := model.Transcribe(ctx, audio)
		if err != nil {
			return 0, fmt.Errorf("transcribe at %s: %w", transcript.FormatTimestamp(audio.From), err)
		}
		if err := write(Heard{Cues: []transcript.Cue{{Text: words, From: audio.From, To: audio.To}}, Duration: duration}); err != nil {
			return 0, err
		}
	}
	return duration, nil
}
