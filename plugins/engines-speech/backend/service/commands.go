package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"

	"github.com/jiva-studio/numen/plugins/engines-speech/backend/domain/language"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/internal/adapter/audio/sound"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/ports"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-speech/backend/usecase/transcribe"
)

const itemID = "speech"

func newCommands(transcriber *transcribe.Transcriber) (*command.Registry, error) {
	commands := command.New()
	return commands, commands.AddWithItems(command.CreateText, newTranscribeCommand(transcriber), listItems)
}

func listItems(context.Context, string) ([]command.Item, error) {
	return []command.Item{{ID: itemID, Title: "command.onThisDevice", Params: map[string]string{"model": "TinyASR"}}}, nil
}

func newTranscribeCommand(transcriber *transcribe.Transcriber) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		if req.ItemID != "" && req.ItemID != itemID {
			return command.Result{}, fmt.Errorf("%w: unknown transcription item %q", command.ErrBadArguments, req.ItemID)
		}
		err := transcriber.Start(ctx, "", req.Path)
		if errors.Is(err, transcribe.ErrCannotStart) {
			return command.Result{}, &command.FailedError{
				Message: getRefusalKey(err), Params: nil, Err: fmt.Errorf("%w: %w", command.ErrUnavailable, err),
			}
		}
		if errors.Is(err, transcribe.ErrAlreadyTranscribing) {
			return command.Result{}, &command.FailedError{
				Message: "error.alreadyTranscribing", Params: map[string]string{"path": req.Path}, Err: err,
			}
		}
		if err != nil {
			return command.Result{}, err
		}
		return command.Result{Message: "command.transcribe", Params: map[string]string{"path": req.Path}, OpenedPath: ""}, nil
	}
}

func getRefusalKey(err error) string {
	switch {
	case errors.Is(err, language.ErrUnsupported):
		return "error.unsupportedLanguage"
	case errors.Is(err, ports.ErrModelMissing), errors.Is(err, ports.ErrNoModel):
		return "error.modelNotDownloaded"
	case errors.Is(err, sound.ErrUnknownFormat), errors.Is(err, sound.ErrDamaged):
		return "error.unreadableRecording"
	}
	return "error.notTranscribed"
}

// automaticRuns starts the transcriptions the follower asks for as work the plugin started on its own.
type automaticRuns struct {
	transcriber *transcribe.Transcriber
	spoken      language.Language
}

func (r automaticRuns) Start(ctx context.Context, vault domain.VaultID, path string, retry func()) (feed.State, error) {
	state, err := r.transcriber.StartInBackground(ctx, vault, path, r.spoken, retry)
	if err != nil {
		return 0, err
	}
	switch state {
	case transcribe.StateDone:
		return feed.StateDone, nil
	case transcribe.StateRunning:
		return feed.StateRunning, nil
	case transcribe.StateStarted:
	}
	return feed.StateStarted, nil
}

func (r automaticRuns) IsRunning(_ context.Context, vault domain.VaultID, path string) (bool, error) {
	return r.transcriber.IsRunning(vault, path), nil
}
