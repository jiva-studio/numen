package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/internal/adapter/speechcall"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

// detectedName is the name of the one connection of the type local-parakeet this plugin reports.
const detectedName = "Local Parakeet"

func newProvider(files *transcribefile.Transcriber, report func(what string, err error)) connection.Provider {
	provider := speech.Provide(nil, fileTranscriber{files: files, report: report})
	provider[connection.OperationDetected] = connection.ServeDetected(detectParakeet)
	return provider
}

// detectParakeet answers connections.detected with one connection of the type, whether or not the model is
// on this machine: the first transcription fetches it.
func detectParakeet(ctx context.Context, _ connection.Call) ([]connection.DetectedConnection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []connection.DetectedConnection{{Name: detectedName, Fields: map[string]string{}, Path: ""}}, nil
}

// fileTranscriber serves speech.transcribe for the local-parakeet connection type. It takes no turn of the
// inference queue: the transcription that asks holds one while it reads the frames. The model ignores the
// language of a request: Parakeet v3 detects it, and v2 recognizes English alone. report receives the
// failures that do not leave the provider.
type fileTranscriber struct {
	files  *transcribefile.Transcriber
	report func(what string, err error)
}

func (f fileTranscriber) Transcribe(
	ctx context.Context, _ connection.Call, request *speech.TranscribeRequest, send func(*speech.TranscribeFrame) error,
) (*speech.TranscribeResult, error) {
	var sendErr error
	duration, err := f.files.TranscribeFile(ctx, request.GetSource(), request.GetMaxMs(), func(heard transcribefile.Heard) error {
		frame := &speech.TranscribeFrame{DurationMs: int64(heard.Duration), Segments: make([]*speech.Segment, len(heard.Cues))}
		for i, cue := range heard.Cues {
			frame.Segments[i] = &speech.Segment{StartMs: int64(cue.From), EndMs: int64(cue.To), Text: cue.Text}
		}
		sendErr = send(frame)
		return sendErr
	})
	switch {
	case err == nil:
		return &speech.TranscribeResult{UsedMs: int64(duration)}, nil
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case sendErr != nil:
		return nil, sendErr
	case errors.Is(err, transcribefile.ErrUnreadable), errors.Is(err, transcribefile.ErrTooLong):
		f.report("transcribe a recording for "+speech.OperationTranscribe, err)
		return nil, connection.NewStopError(connection.ReasonInvalidRequest)
	}
	f.report("transcribe a recording for "+speech.OperationTranscribe, err)
	return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
}

// newSpeechCall returns the model of each transcription: a call of speech.transcribe through caller.
func newSpeechCall(caller connection.Caller) transcribe.Engines {
	return func(context.Context) (ports.Recognizer, error) {
		return speechcall.New(caller), nil
	}
}
