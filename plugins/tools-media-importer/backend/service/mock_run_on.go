//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download/downloadtest"
)

func chooseFetcherOpener(normal openFetcher) openFetcher {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(tools download.Tools, _ fetch.Config) ports.Fetcher { return downloadtest.NewMock(tools.Web) }
}
