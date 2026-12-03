// Package downloadwire answers the methods that download an absent file of a vault, drop that download and list the
// downloads that run.
package downloadwire

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
)

// Deps are what the methods need.
type Deps struct {
	Fetch            fetchfile.Deps
	Entries          ports.DownloadEntries
	GetReceivedBytes func(header []byte, nextChunk uint64) int64
}

// Downloads answers the methods of the downloads.
type Downloads struct {
	fetch    *fetchfile.FetchFile
	drop     *dropdownload.DropDownload
	list     *listdownloads.ListDownloads
	progress *fetchprogress.GetFetchProgress
}

// New returns the methods over the dependencies.
func New(deps Deps) *Downloads {
	fetch := fetchfile.NewFetchFile(deps.Fetch)
	return &Downloads{
		fetch: fetch,
		drop:  dropdownload.NewDropDownload(dropdownload.Deps{Host: deps.Fetch.Host, State: deps.Fetch.State}),
		list:  listdownloads.NewListDownloads(listdownloads.Deps{Host: deps.Fetch.Host, Entries: deps.Entries, GetReceivedBytes: deps.GetReceivedBytes}),
		progress: fetchprogress.NewGetFetchProgress(fetchprogress.Deps{
			Runs: fetch, Entries: deps.Entries, GetReceivedBytes: deps.GetReceivedBytes,
		}),
	}
}

// Close stops the downloads that run and refuses new ones, so that the next session builds its own over the same parts.
func (d *Downloads) Close() { d.fetch.Close() }

// FetchFile downloads the absent file at the path of the vault.
func (d *Downloads) FetchFile(ctx context.Context, request api.FetchFileRequest) (api.FetchFileResponse, error) {
	return api.FetchFileResponse{}, d.fetch.Execute(ctx, domain.VaultID(request.VaultID), request.Path)
}

// DropDownload removes the download of the file at the path of the vault.
func (d *Downloads) DropDownload(ctx context.Context, request api.DropDownloadRequest) (api.DropDownloadResponse, error) {
	return api.DropDownloadResponse{}, d.drop.Execute(ctx, domain.VaultID(request.VaultID), request.Path)
}

// GetDownloads lists the downloads that were started and not finished, with the bytes that came and the size of
// each file.
func (d *Downloads) GetDownloads(ctx context.Context, _ api.GetDownloadsRequest) (api.GetDownloadsResponse, error) {
	downloads, err := d.list.Execute(ctx)
	if err != nil {
		return api.GetDownloadsResponse{Downloads: nil}, err
	}
	listed := make([]api.Download, 0, len(downloads))
	for _, one := range downloads {
		listed = append(listed, api.Download{VaultID: string(one.Vault), Path: one.Path, Bytes: one.Bytes, Total: one.Total})
	}
	return api.GetDownloadsResponse{Downloads: listed}, nil
}

// GetFetchProgress says how many bytes of the running download of the file at the path of the vault have come. No download
// of the path running is not known.
func (d *Downloads) GetFetchProgress(ctx context.Context, request api.GetFetchProgressRequest) (api.GetFetchProgressResponse, error) {
	progress, err := d.progress.Execute(ctx, domain.VaultID(request.VaultID), request.Path)
	return api.GetFetchProgressResponse{IsKnown: progress.IsKnown, BytesDone: progress.BytesDone, BytesTotal: progress.BytesTotal}, err
}
