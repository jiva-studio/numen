//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

// chooseFetcherOpener returns the opener of the mock downloader while the host runs the plugin on mock engines,
// and the opener it is given otherwise.
func chooseFetcherOpener(normal openFetcher) openFetcher {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(tools download.Tools, _ fetch.Config) ports.Fetcher { return download.NewMock(tools.Web) }
}
