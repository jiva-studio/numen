package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/domain/speechlanguage"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/numen-compute/backend/usecase/transcribe"
)

const computeItemID = "compute"

func newCommands(transcriber *transcribe.Transcriber) (*command.Registry, error) {
	commands := command.New()
	return commands, commands.AddWithItems(command.CreateText, newTranscribeCommand(transcriber), listComputeItems)
}

func listComputeItems(context.Context, string) ([]command.Item, error) {
	return []command.Item{{ID: computeItemID, Title: "Numen Compute"}}, nil
}

func newTranscribeCommand(transcriber *transcribe.Transcriber) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		if req.ItemID != "" && req.ItemID != computeItemID {
			return command.Result{}, fmt.Errorf("%w: unknown transcription item %q", command.ErrBadArguments, req.ItemID)
		}
		if err := transcriber.Start(ctx, "", req.Path); errors.Is(err, speechlanguage.ErrUnsupported) {
			return command.Result{}, fmt.Errorf("%w: %w", command.ErrUnavailable, err)
		} else if err != nil {
			return command.Result{}, err
		}
		return command.Result{Message: "transcribing " + req.Path, OpenedPath: ""}, nil
	}
}

// transcriptionRuns starts the transcriptions the follower asks for as work the plugin started on its own.
type transcriptionRuns struct {
	transcriber *transcribe.Transcriber
}

func (r transcriptionRuns) Start(ctx context.Context, vault domain.VaultID, path string, retry func()) (feed.State, error) {
	state, err := r.transcriber.StartInBackground(ctx, vault, path, retry)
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

func (r transcriptionRuns) IsRunning(_ context.Context, vault domain.VaultID, path string) (bool, error) {
	return r.transcriber.IsRunning(vault, path), nil
}
