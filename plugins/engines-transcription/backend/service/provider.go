package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribefile"
)

func newProvider(files *transcribefile.Transcriber, report func(what string, err error)) connection.Provider {
	return speech.Provide(nil, fileTranscriber{files: files, report: report})
}

// fileTranscriber serves speech.transcribe for the local-parakeet connection type. The model ignores the
// language of a request: Parakeet v3 detects it, and v2 recognizes English alone. report receives the
// failures that do not leave the provider.
type fileTranscriber struct {
	files  *transcribefile.Transcriber
	report func(what string, err error)
}

func (f fileTranscriber) Transcribe(ctx context.Context, _ connection.Call, request *speech.TranscribeRequest) (*speech.TranscribeResult, error) {
	heard, err := f.files.TranscribeFile(ctx, request.GetSource(), request.GetMaxMs())
	switch {
	case err == nil:
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case errors.Is(err, transcribefile.ErrUnreadable), errors.Is(err, transcribefile.ErrTooLong):
		f.report("transcribe a recording for "+speech.OperationTranscribe, err)
		return nil, connection.NewStopError(connection.ReasonInvalidRequest)
	default:
		f.report("transcribe a recording for "+speech.OperationTranscribe, err)
		return nil, connection.NewTryNextError(connection.ReasonUnavailable, 0)
	}
	result := &speech.TranscribeResult{Segments: make([]*speech.Segment, len(heard.Cues)), UsedMs: int64(heard.Duration)}
	for i, cue := range heard.Cues {
		result.Segments[i] = &speech.Segment{StartMs: int64(cue.From), EndMs: int64(cue.To), Text: cue.Text}
	}
	return result, nil
}
