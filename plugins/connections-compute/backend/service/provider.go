package service

import (
	"context"
	"errors"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/connection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/speech"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/recording"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/domain/session"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/ports"
	"github.com/jiva-studio/numen/plugins/connections-compute/backend/usecase/transcribe"
)

// detectedName is the name of the one connection of the type numen-compute.
const detectedName = "Numen Compute"

// languageAuto is the language of a request that leaves the language to the provider.
const languageAuto = "auto"

func newProvider(transcription *transcribe.Transcribe, clock ports.Clock) connection.Provider {
	provider := speech.Provide(nil, transcriber{transcription: transcription, clock: clock})
	provider[connection.OperationDetected] = connection.ServeDetected(detectConnections)
	return provider
}

// detectConnections answers the one connection of Numen Compute: it needs no key, and the process runs only
// while this device has an identity to sign in with.
func detectConnections(ctx context.Context, _ connection.Call) ([]connection.DetectedConnection, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return []connection.DetectedConnection{{Name: detectedName, Fields: map[string]string{}, Path: ""}}, nil
}

// transcriber serves speech.transcribe for the connection type numen-compute.
type transcriber struct {
	transcription *transcribe.Transcribe
	clock         ports.Clock
}

func (t transcriber) Transcribe(ctx context.Context, _ connection.Call, request *speech.TranscribeRequest) (*speech.TranscribeResult, error) {
	language := request.GetLanguage()
	if language == languageAuto {
		language = ""
	}
	heard, err := t.transcription.Execute(ctx, request.GetSource(), language, time.Duration(request.GetMaxMs())*time.Millisecond)
	if err != nil {
		return nil, t.getFailure(ctx, err)
	}
	result := &speech.TranscribeResult{Segments: make([]*speech.Segment, len(heard.Segments)), UsedMs: heard.Used.Milliseconds()}
	for i, one := range heard.Segments {
		result.Segments[i] = &speech.Segment{StartMs: one.Start.Milliseconds(), EndMs: one.End.Milliseconds(), Text: one.Text}
	}
	return result, nil
}

func (t transcriber) getFailure(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if limit, isLimit := errors.AsType[session.LimitReachedError](err); isLimit {
		return connection.NewTryNextError(connection.ReasonRateLimited, limit.Until.Sub(t.clock.Now()))
	}
	switch {
	case errors.Is(err, recording.ErrNotWAV), errors.Is(err, recording.ErrTooLong):
		return connection.NewStopError(connection.ReasonInvalidRequest)
	case errors.Is(err, session.ErrNoIdentity), errors.Is(err, session.ErrUnauthenticated):
		return connection.NewTryNextError(connection.ReasonRejectedKey, 0)
	}
	return connection.NewTryNextError(connection.ReasonUnavailable, 0)
}
