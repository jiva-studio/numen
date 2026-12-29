package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/fileprovider"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/numen-sync/backend/wire/providerwire"
)

// fileProvider serves the download methods of the backend to the core as the file provider.
type fileProvider struct{ runtime *runtime }

func (p fileProvider) FetchFile(ctx context.Context, vaultID, path string) error {
	_, err := handle(ctx, p.runtime, api.MethodFetchFile, func(b *Backend) (api.FetchFileResponse, error) {
		return b.Downloads.FetchFile(ctx, api.FetchFileRequest{VaultID: vaultID, Path: path})
	})
	return providerwire.NewActionError(err)
}

func (p fileProvider) DropDownload(ctx context.Context, vaultID, path string) error {
	b, err := p.runtime.getBackend()
	if err == nil {
		_, err = b.Downloads.DropDownload(ctx, api.DropDownloadRequest{VaultID: vaultID, Path: path})
	}
	return providerwire.NewDropError(ctx, err, p.runtime.failures.Describe)
}

func (p fileProvider) GetDownloadProgress(ctx context.Context, vaultID, path string) (fileprovider.Progress, error) {
	answer, err := handle(ctx, p.runtime, api.MethodGetDownloadProgress, func(b *Backend) (api.GetDownloadProgressResponse, error) {
		return b.Downloads.GetDownloadProgress(ctx, api.GetDownloadProgressRequest{VaultID: vaultID, Path: path})
	})
	return fileprovider.Progress{IsKnown: answer.IsKnown, BytesDone: answer.BytesDone, BytesTotal: answer.BytesTotal}, providerwire.NewError(err)
}
