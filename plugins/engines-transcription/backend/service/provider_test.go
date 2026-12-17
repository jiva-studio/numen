package service

import (
	"context"
	"errors"
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech/speechtest"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

func newSpeechProvider(openErr error, reported *[]error) connection.Provider {
	files := transcribefile.New(func(ctx context.Context) (ports.Recognizer, error) {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if openErr != nil {
			return nil, openErr
		}
		return &listeningRecognizer{startCh: make(chan struct{}), release: closedChannel()}, nil
	})
	return newProvider(files, func(_ string, err error) { *reported = append(*reported, err) })
}

func closedChannel() chan struct{} {
	released := make(chan struct{})
	close(released)
	return released
}

func newLocalParakeetCall() connection.Call {
	return connection.Call{ConnectionID: "parakeet", Type: "local-parakeet"}
}

func TestProviderTranscribesARecordingIntoSegments(t *testing.T) {
	var reported []error

	result, err := speechtest.Transcribe(t.Context(), newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
		Source: []byte(lectureSound), Language: "en", Format: "audio/vnd.wave",
	})

	if err != nil {
		t.Fatal(err)
	}
	segments := result.GetSegments()
	if len(segments) != 1 || segments[0].GetText() != "first words" || segments[0].GetStartMs() != 0 || segments[0].GetEndMs() != 1000 || result.GetUsedMs() != 1000 {
		t.Errorf("Transcribe = %v, want the one stretch of the lecture over 1000 ms", result)
	}
	if len(reported) != 0 {
		t.Errorf("reported %v, want nothing", reported)
	}
}

func TestProviderRefusesARecordingLongerThanTheLimit(t *testing.T) {
	var reported []error

	_, err := speechtest.Transcribe(t.Context(), newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
		Source: []byte(lectureSound), MaxMs: 999,
	})

	if !connection.IsStop(err) || len(reported) != 1 || !errors.Is(reported[0], transcribefile.ErrTooLong) {
		t.Errorf("Transcribe = %v, reported %v, want a stop for the length", err, reported)
	}
}

func TestProviderWithAModelThatCannotOpenLetsTheNextRowTry(t *testing.T) {
	var reported []error

	_, err := speechtest.Transcribe(t.Context(), newSpeechProvider(errors.New("offline"), &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
		Source: []byte(lectureSound),
	})

	if _, isTryNext := connection.IsTryNext(err); !isTryNext || len(reported) != 1 || !errors.Is(reported[0], transcribefile.ErrNoModel) {
		t.Errorf("Transcribe = %v, reported %v, want a try-next for the model", err, reported)
	}
}

func TestProviderAnswersACanceledCallWithTheErrorOfTheContext(t *testing.T) {
	var reported []error
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := speechtest.Transcribe(ctx, newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{Source: []byte(lectureSound)})

	if !errors.Is(err, context.Canceled) || len(reported) != 0 {
		t.Errorf("Transcribe = %v, reported %v, want the cancellation and nothing reported", err, reported)
	}
}
