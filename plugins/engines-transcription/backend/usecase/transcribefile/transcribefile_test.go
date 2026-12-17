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

func TestTranscribeFileReturnsTheCuesOfEverySegment(t *testing.T) {
	model := &harbor{}

	heard, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0)

	want := []transcript.Cue{{Text: "The ferry leaves at noon.", From: 0, To: 1800}, {Text: "Bring a coat.", From: 2100, To: 3900}}
	if err != nil || !slices.Equal(heard.Cues, want) || heard.Duration != 5000 {
		t.Errorf("TranscribeFile = %+v, %v, want %v over 5000 ms", heard, err, want)
	}
	if model.closed != 1 {
		t.Errorf("the recording was closed %d times, want once", model.closed)
	}
}

func TestTranscribeFileRefusesARecordingLongerThanTheLimit(t *testing.T) {
	model := &harbor{}

	_, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 4999)

	if !errors.Is(err, transcribefile.ErrTooLong) || model.closed != 1 {
		t.Errorf("TranscribeFile = %v, closed %d times, want ErrTooLong and the recording closed", err, model.closed)
	}
}

func TestTranscribeFileAcceptsARecordingAsLongAsTheLimit(t *testing.T) {
	_, err := newTranscriber(&harbor{}, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 5000)

	if err != nil {
		t.Errorf("TranscribeFile = %v, want a recording of exactly the limit heard", err)
	}
}

func TestTranscribeFileOfAModelThatCannotOpenIsErrNoModel(t *testing.T) {
	offline := errors.New("offline")

	_, err := newTranscriber(nil, offline).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0)

	if !errors.Is(err, transcribefile.ErrNoModel) || !errors.Is(err, offline) {
		t.Errorf("TranscribeFile = %v, want ErrNoModel with the cause", err)
	}
}

func TestTranscribeFileOfARecordingTheModelCannotOpenIsErrUnreadable(t *testing.T) {
	_, err := newTranscriber(&harbor{openErr: errors.New("no RIFF header")}, nil).TranscribeFile(t.Context(), []byte("ferry"), 0)

	if !errors.Is(err, transcribefile.ErrUnreadable) {
		t.Errorf("TranscribeFile = %v, want ErrUnreadable", err)
	}
}

func TestTranscribeFileReturnsTheFailureOfASegment(t *testing.T) {
	model := &harbor{transcribeErr: errors.New("decoder failed")}

	heard, err := newTranscriber(model, nil).TranscribeFile(t.Context(), []byte("RIFF ferry"), 0)

	if err == nil || errors.Is(err, transcribefile.ErrUnreadable) || heard.Cues != nil || model.closed != 1 {
		t.Errorf("TranscribeFile = %+v, %v, closed %d times, want the failure of the segment and the recording closed", heard, err, model.closed)
	}
}
