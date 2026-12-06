//go:build numen_debug

package service

import (
	"testing"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/webpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
)

const mockVideoAddress = "https://www.youtube.com/watch?v=tidalmill01"

func openFetcherOfTool(tool string) openFetcher {
	return func(download.Tools, fetch.Config) ports.Fetcher { return namedFetcher{tool: tool} }
}

type namedFetcher struct {
	ports.Fetcher
	tool string
}

func TestAMockRunOpensTheMockDownloader(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, hostcall.RunModeMock)
	tools := download.Tools{Web: webpage.New()}

	opened := chooseFetcherOpener(openFetcherOfTool("normal"))(tools, fetch.Config{})

	if tool := opened.GetDownloadModel(t.Context(), mockVideoAddress).Tool; tool != "mock" {
		t.Errorf("the downloader of a mock run is %q, want the mock", tool)
	}
}

func TestANormalRunOpensTheGivenFetcher(t *testing.T) {
	t.Setenv(hostcall.RunModeEnv, "")

	opened := chooseFetcherOpener(openFetcherOfTool("normal"))(download.Tools{}, fetch.Config{})

	if _, isGiven := opened.(namedFetcher); !isGiven {
		t.Errorf("a normal run opened %T, want the given fetcher", opened)
	}
}
