package service

import (
	"context"
	"errors"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/providerwire"
)

// fileProvider serves the download methods of the backend to the core as the file provider.
type fileProvider struct{ runtime *runtime }

func newFileProvider(r *runtime) fileProvider { return fileProvider{runtime: r} }

func (p fileProvider) FetchFile(ctx context.Context, vaultID, path string) error {
	_, err := handle(ctx, p.runtime, api.MethodFetchFile, func(b *Backend) (api.FetchFileResponse, error) {
		return b.Downloads.FetchFile(ctx, api.FetchFileRequest{VaultID: vaultID, Path: path})
	})
	return providerwire.NewError(err)
}

func (p fileProvider) DropDownload(ctx context.Context, vaultID, path string) error {
	backend, err := p.runtime.getBackend()
	if err == nil {
		_, err = backend.Downloads.DropDownload(ctx, api.DropDownloadRequest{VaultID: vaultID, Path: path})
		if err == nil {
			return nil
		}
	}
	code, text := p.runtime.failures.Describe(ctx, api.MethodDropDownload, err)
	switch {
	case errors.Is(err, host.ErrChanged):
		return fileprovider.NewDropError(fileprovider.CodeChanged, text)
	case errors.Is(err, host.ErrNotExist), code == server.CodeNotFound:
		return fileprovider.NewDropError(fileprovider.CodeNotFound, text)
	case code == server.CodeUnavailable:
		return fileprovider.NewDropError(fileprovider.CodeUnavailable, text)
	case code == server.CodeFailedPrecondition:
		return fileprovider.NewDropError(fileprovider.CodeFailed, text)
	default:
		return providerwire.NewError(server.NewAPIError(code, text))
	}
}

func (p fileProvider) GetDownloadProgress(ctx context.Context, vaultID, path string) (fileprovider.Progress, error) {
	answer, err := handle(ctx, p.runtime, api.MethodGetDownloadProgress, func(b *Backend) (api.GetDownloadProgressResponse, error) {
		return b.Downloads.GetDownloadProgress(ctx, api.GetDownloadProgressRequest{VaultID: vaultID, Path: path})
	})
	return fileprovider.Progress{IsKnown: answer.IsKnown, BytesDone: answer.BytesDone, BytesTotal: answer.BytesTotal}, providerwire.NewError(err)
}
