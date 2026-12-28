package service

import (
	"context"
	"fmt"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/domain/settings"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/feed"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/model"
	"github.com/jiva-studio/numen/plugins/engines-transcription/backend/usecase/transcribe"
)

type openModel func(context.Context, settings.ParakeetModel) (model.Model, error)

func newCommands(transcriber *transcribe.Transcriber, open openModel) (*command.Registry, error) {
	commands := command.New()
	return commands, commands.AddWithItems(command.CreateText, newTranscribeCommand(transcriber, open), listModels)
}

func newTranscribeCommand(transcriber *transcribe.Transcriber, open openModel) command.Run {
	return func(ctx context.Context, req command.Request) (command.Result, error) {
		isStarted, err := startTranscription(ctx, transcriber, open, req)
		if err != nil {
			return command.Result{}, err
		}
		if !isStarted {
			return command.Result{}, &command.FailedError{
				Message: "error.alreadyTranscribing", Params: map[string]string{"path": req.Path}, Err: transcribe.ErrAlreadyTranscribing,
			}
		}
		return command.Result{Message: "command.transcribe", Params: map[string]string{"path": req.Path}, OpenedPath: ""}, nil
	}
}

func listModels(context.Context, string) ([]command.Item, error) {
	models := getCommandModels()
	items := make([]command.Item, 0, len(models))
	for _, one := range models {
		items = append(items, command.Item{ID: one.Name, Title: "command.onThisDevice", Params: map[string]string{"model": one.Title}})
	}
	return items, nil
}

func startTranscription(ctx context.Context, transcriber *transcribe.Transcriber, open openModel, req command.Request) (bool, error) {
	if req.ItemID == "" {
		return transcriber.Start(ctx, "", req.Path)
	}
	selected, ok := settings.FindModel(req.ItemID)
	if !ok {
		return false, fmt.Errorf("%w: unknown transcription model %q", command.ErrBadArguments, req.ItemID)
	}
	return transcriber.StartWithModel(ctx, "", req.Path, selected.Name, func(ctx context.Context) (transcribe.OpenedModel, error) {
		return open(ctx, selected)
	})
}

func newFollower(requests *transcribe.Requests, feeds func(domain.VaultID) feed.Vault, report func(string, error)) *feed.Follower {
	return feed.New(feeds, requestRuns{requests: requests}, report)
}

// requestRuns starts the transcriptions the follower asks for through the requests.
type requestRuns struct {
	requests *transcribe.Requests
}

func (r requestRuns) Start(ctx context.Context, vault domain.VaultID, path string) (feed.State, error) {
	out, err := r.requests.CreateInBackground(ctx, vault, path)
	if err != nil {
		return 0, err
	}
	switch out.State {
	case transcribe.StateDone:
		return feed.StateDone, nil
	case transcribe.StateRunning:
		return feed.StateRunning, nil
	}
	return feed.StateStarted, nil
}

func (r requestRuns) IsRunning(_ context.Context, vault domain.VaultID, path string) (bool, error) {
	return r.requests.IsRunning(vault, path), nil
}
