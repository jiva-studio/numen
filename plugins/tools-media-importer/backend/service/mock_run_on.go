//go:build numen_debug

package service

import (
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/mockvideo"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

func chooseFetcherOpener(normal openFetcher) openFetcher {
	if !hostcall.IsMockRun() {
		return normal
	}
	return func(tools download.Tools, _ fetch.Config) ports.Fetcher {
		return download.NewFromProviders(
			[]download.Provider{mockvideo.Video{}, download.NewPages(tools.Web)},
			[]download.Player{mockvideo.Video{}},
		)
	}
}
