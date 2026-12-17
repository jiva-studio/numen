package transcribefile_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/transcript"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

// harbor is a model that finds two stretches of speech in every recording, which lasts 5 seconds.
type harbor struct {
	openErr       error
	transcribeErr error
	closed        int
}

func (h *harbor) Open(_ context.Context, raw []byte) (ports.Recording, error) {
	if h.openErr != nil {
		return nil, h.openErr
	}
	return &harborRecording{model: h, raw: raw}, nil
}

func (h *harbor) Transcribe(_ context.Context, audio speech.Audio) (string, error) {
	if h.transcribeErr != nil {
		return "", h.transcribeErr
	}
	return map[int]string{0: "The ferry leaves at noon.", 2100: "Bring a coat."}[audio.From], nil
}

type harborRecording struct {
	model *harbor
	raw   []byte
}

func (r *harborRecording) GetDuration() int { return 5000 }

func (r *harborRecording) GetSegments(_ context.Context, from, count int) ([]speech.Audio, error) {
	if from != 0 || count != 0 {
		return nil, errors.New("want every segment from the start")
	}
	return []speech.Audio{{From: 0, To: 1800}, {From: 2100, To: 3900}}, nil
}

func (r *harborRecording) Close() error {
	r.model.closed++
	return nil
}

func newTranscriber(model *harbor, openErr error) *transcribefile.Transcriber {
	return transcribefile.New(func(context.Context) (ports.Recognizer, error) {
		if openErr != nil {
			return nil, openErr
		}
		return model, nil
	})
}

// collect keeps what TranscribeFile hands over; failAt fails the write of that index.
type collect struct {
	heard  []transcribefile.Heard
	failAt int
	err    error
}

func (c *collect) write(heard transcribefile.Heard) error {
	if c.err != nil && len(c.heard) == c.failAt {
		return c.err
	}
	c.heard = append(c.heard, heard)
	return nil
}

func TestTranscribeFileHandsOverTheLengthThenEachCue(t *testing.T) {
	model := &harbor{}
	written := &collect{}

	duration, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0, written.write)

	want := []transcribefile.Heard{
		{Cues: nil, Duration: 5000},
		{Cues: []transcript.Cue{{Text: "The ferry leaves at noon.", From: 0, To: 1800}}, Duration: 5000},
		{Cues: []transcript.Cue{{Text: "Bring a coat.", From: 2100, To: 3900}}, Duration: 5000},
	}
	isSame := slices.EqualFunc(written.heard, want, func(a, b transcribefile.Heard) bool {
		return a.Duration == b.Duration && slices.Equal(a.Cues, b.Cues)
	})
	if err != nil || duration != 5000 || !isSame {
		t.Errorf("TranscribeFile = %d, %v, wrote %+v, want %+v over 5000 ms", duration, err, written.heard, want)
	}
	if model.closed != 1 {
		t.Errorf("the recording was closed %d times, want once", model.closed)
	}
}

func TestTranscribeFileRefusesARecordingLongerThanTheLimit(t *testing.T) {
	model := &harbor{}
	written := &collect{}

	_, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 4999, written.write)

	if !errors.Is(err, transcribefile.ErrTooLong) || model.closed != 1 || len(written.heard) != 0 {
		t.Errorf("TranscribeFile = %v, closed %d times, wrote %v, want ErrTooLong, nothing written and the recording closed", err, model.closed, written.heard)
	}
}

func TestTranscribeFileAcceptsARecordingAsLongAsTheLimit(t *testing.T) {
	_, err := newTranscriber(&harbor{}, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 5000, (&collect{}).write)

	if err != nil {
		t.Errorf("TranscribeFile = %v, want a recording of exactly the limit heard", err)
	}
}

func TestTranscribeFileOfAModelThatCannotOpenIsErrNoModel(t *testing.T) {
	offline := errors.New("offline")

	_, err := newTranscriber(nil, offline).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0, (&collect{}).write)

	if !errors.Is(err, transcribefile.ErrNoModel) || !errors.Is(err, offline) {
		t.Errorf("TranscribeFile = %v, want ErrNoModel with the cause", err)
	}
}

func TestTranscribeFileOfARecordingTheModelCannotOpenIsErrUnreadable(t *testing.T) {
	_, err := newTranscriber(&harbor{openErr: errors.New("no RIFF header")}, nil).TranscribeFile(t.Context(), []byte("ferry"), 0, (&collect{}).write)

	if !errors.Is(err, transcribefile.ErrUnreadable) {
		t.Errorf("TranscribeFile = %v, want ErrUnreadable", err)
	}
}

func TestTranscribeFileReturnsTheFailureOfASegmentAfterTheCuesBefore(t *testing.T) {
	model := &harbor{transcribeErr: errors.New("decoder failed")}
	written := &collect{}

	_, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0, written.write)

	if err == nil || errors.Is(err, transcribefile.ErrUnreadable) || len(written.heard) != 1 || model.closed != 1 {
		t.Errorf("TranscribeFile = %v, wrote %+v, closed %d times, want the failure of the segment after the length and the recording closed", err, written.heard, model.closed)
	}
}

func TestTranscribeFileStopsAtTheFirstWriteThatFails(t *testing.T) {
	gone := errors.New("the call is gone")
	model := &harbor{}
	written := &collect{failAt: 1, err: gone}

	_, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0, written.write)

	if !errors.Is(err, gone) || len(written.heard) != 1 || model.closed != 1 {
		t.Errorf("TranscribeFile = %v, wrote %+v, closed %d times, want the error of the write after the length", err, written.heard, model.closed)
	}
}
