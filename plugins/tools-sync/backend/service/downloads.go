package service

import (
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/blobseal"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/internal/adapter/hoststore"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/dropdownload"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchfile"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/fetchprogress"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/usecase/listdownloads"
	"github.com/jiva-studio/numen/plugins/tools-sync/backend/wire/downloadwire"
)

func newDownloads(fetch *fetchfile.FetchFile, host ports.Host, state *hoststore.State) *downloadwire.Downloads {
	return downloadwire.New(
		fetch,
		dropdownload.NewDropDownload(dropdownload.Deps{Host: host, State: state}),
		listdownloads.NewListDownloads(listdownloads.Deps{Host: host, Entries: state, GetReceivedBytes: blobseal.GetReceivedBytes}),
		fetchprogress.NewGetFetchProgress(fetchprogress.Deps{Runs: fetch, Entries: state, GetReceivedBytes: blobseal.GetReceivedBytes}),
	)
}
