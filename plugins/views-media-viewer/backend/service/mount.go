// Package service registers the audio recorder on the plugin server.
package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/api"
	"github.com/jiva-studio/numen/plugins/views-media-viewer/backend/usecase/save"
)

// Mount binds the recorder to the vault file writer.
func Mount(s *server.Server) error {
	vaults, err := host.NewHostFromEnv()
	if err != nil {
		return err
	}
	recorder := save.New(func(id domain.VaultID) save.Files { return vaults.Files.With(id) })
	methods := s.NewAPI(api.Service)
	server.Handle(methods, api.SaveRecording, func(ctx context.Context, req api.SaveRequest) (api.SaveResponse, error) {
		return saveRecording(ctx, recorder, req)
	})
	return methods.Err()
}

func saveRecording(ctx context.Context, recorder save.UseCase, req api.SaveRequest) (api.SaveResponse, error) {
	path, err := recorder.Execute(ctx, save.Recording{
		VaultID: req.VaultID, Folder: req.Folder, MediaType: req.MediaType, StartedAt: req.StartedAt, Content: req.Content,
	})
	if invalid, ok := errors.AsType[save.InvalidError](err); ok {
		return api.SaveResponse{}, server.NewAPIError(server.CodeInvalidArgument, invalid.Error())
	}
	if err != nil {
		return api.SaveResponse{}, err
	}
	return api.SaveResponse{Path: path}, nil
}
