// Package downloadtest provides a synthetic video downloader for tests.
package downloadtest

import (
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/mockvideo"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

// NewMock answers video sites with mockvideo.Video and reads other pages through web.
func NewMock(web download.Web) *download.Downloader {
	return download.NewFromProviders(
		[]download.Provider{mockvideo.Video{}, download.NewPages(web)},
		[]download.Player{mockvideo.Video{}},
	)
}
