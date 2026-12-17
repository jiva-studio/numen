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

func TestProviderSendsTheLengthThenTheSegmentsOfARecording(t *testing.T) {
	var reported []error

	frames, result, err := speechtest.Transcribe(t.Context(), newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
		Source: []byte(lectureSound), Language: "en", Format: "audio/vnd.wave",
	})

	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 2 || frames[0].GetDurationMs() != 1000 || len(frames[0].GetSegments()) != 0 || result.GetUsedMs() != 1000 {
		t.Fatalf("Transcribe = %v, %v, want the length of 1000 ms, then one frame, and 1000 ms used", frames, result)
	}
	segments := frames[1].GetSegments()
	if len(segments) != 1 || segments[0].GetText() != "first words" || segments[0].GetStartMs() != 0 || segments[0].GetEndMs() != 1000 {
		t.Errorf("the second frame holds %v, want the one stretch of the lecture over 1000 ms", segments)
	}
	if len(reported) != 0 {
		t.Errorf("reported %v, want nothing", reported)
	}
}

func TestProviderRefusesARecordingLongerThanTheLimit(t *testing.T) {
	var reported []error

	frames, _, err := speechtest.Transcribe(t.Context(), newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
		Source: []byte(lectureSound), MaxMs: 999,
	})

	if !connection.IsStop(err) || len(frames) != 0 || len(reported) != 1 || !errors.Is(reported[0], transcribefile.ErrTooLong) {
		t.Errorf("Transcribe = %v after %v, reported %v, want a stop for the length before any frame", err, frames, reported)
	}
}

func TestProviderWithAModelThatCannotOpenLetsTheNextRowTry(t *testing.T) {
	var reported []error

	_, _, err := speechtest.Transcribe(t.Context(), newSpeechProvider(errors.New("offline"), &reported), newLocalParakeetCall(), &speech.TranscribeRequest{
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

	_, _, err := speechtest.Transcribe(ctx, newSpeechProvider(nil, &reported), newLocalParakeetCall(), &speech.TranscribeRequest{Source: []byte(lectureSound)})

	if !errors.Is(err, context.Canceled) || len(reported) != 0 {
		t.Errorf("Transcribe = %v, reported %v, want the cancellation and nothing reported", err, reported)
	}
}

func TestProviderEndsTheCallWithTheErrorOfASendThatFails(t *testing.T) {
	var reported []error
	gone := errors.New("the stream is gone")
	files := fileTranscriber{files: transcribefile.New(func(context.Context) (ports.Recognizer, error) {
		return &listeningRecognizer{startCh: make(chan struct{}), release: closedChannel()}, nil
	}), report: func(_ string, err error) { reported = append(reported, err) }}

	_, err := files.Transcribe(t.Context(), newLocalParakeetCall(), &speech.TranscribeRequest{Source: []byte(lectureSound)}, func(*speech.TranscribeFrame) error { return gone })

	if !errors.Is(err, gone) || len(reported) != 0 {
		t.Errorf("Transcribe = %v, reported %v, want the error of the send and nothing reported", err, reported)
	}
}

func TestProviderDetectsTheLocalParakeet(t *testing.T) {
	var reported []error
	if newSpeechProvider(nil, &reported)[connection.OperationDetected] == nil {
		t.Fatalf("the provider does not serve %s", connection.OperationDetected)
	}

	detected, err := detectParakeet(t.Context(), connection.Call{Type: "local-parakeet"})

	if err != nil || len(detected) != 1 || detected[0].Name != "Local Parakeet" || len(detected[0].Fields) != 0 {
		t.Errorf("detectParakeet = %+v, %v, want the one connection Local Parakeet", detected, err)
	}
}
