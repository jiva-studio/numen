// Package service is the backend of the media importer plugin: it makes link notes, fetches the text
// their addresses publish as text versions of them, copies the videos they point at to be played
// in their place, and serves the importer API and the plugin's commands.
package service

import (
	"context"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/domain/fetch"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/linkjson"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/playerpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/process"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/tempfiles"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/webpage"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/internal/adapter/ytdlpjson"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/download"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/fetchers"
	"github.com/jiva-studio/numen/plugins/tools-media-importer/backend/usecase/link"
)

// PluginID is the identity the manifest gives the plugin.
const PluginID = "md.numen.tools.media.importer"

func openHostAt(endpoint hostcall.Endpoint) link.Host {
	client := host.NewHost(endpoint)
	store := host.NewStoreClient(endpoint)
	texts := host.NewTextClient(endpoint)
	return link.Host{
		PluginID: PluginID,
		GetVault: func(id domain.VaultID) link.Vault {
			on := client.With(id)
			return link.Vault{Files: vaultFiles{on.Files, on.Files, on.Vaults, on.Notes}, Writer: on.Files, Feed: on.Files}
		},
		Store: func(id domain.VaultID) link.Folder {
			on := store.With(id)
			return link.Folder{Files: on, Writer: on}
		},
		GetTexts: func(id domain.VaultID) link.Texts { return texts.With(id) },
		Queue:    host.NewQueueClient(endpoint),
		Clock:    clock.System{},
		Entropy:  random.Entropy{},
		Report:   process.NewRunner(clock.System{}).ReportError,
	}
}

// useCases is the use cases of the links of one host, sharing one background work.
type useCases struct {
	notes        *link.Notes
	texts        *link.TextFetch
	copies       *link.MediaCopy
	missingTexts *link.MissingTexts
	importer     *link.Importer
}

func newUseCases(hosted link.Host, work *link.Background, fetcher func() ports.Fetcher, settings func() fetch.Settings) useCases {
	// fetcher and settings are called on every fetch, so a changed setting applies to the next one.
	notes := link.NewNotes(hosted, work, fetcher, playerpage.Renderer{})
	texts := link.NewTextFetch(hosted, work, fetcher, settings, linkjson.Codec{})
	copies := link.NewMediaCopy(hosted, work, fetcher, settings)
	return useCases{
		notes: notes, texts: texts, copies: copies,
		missingTexts: link.NewMissingTexts(hosted, work, texts, settings),
		importer:     link.NewImporter(work, notes, texts, copies),
	}
}

// App is the backend of the plugin: Mount registers its services, and HandleEvent downloads the missing
// captions the file change feed names on each onFilesChanged event.
type App struct {
	missingTexts *link.MissingTexts
}

func NewApp() *App { return &App{missingTexts: nil} }

// HandleEvent downloads, in the background, the missing captions of the link notes the file change feed
// names on an onFilesChanged event, and ignores any other event.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	if _, ok := host.ReadFilesChangedEvent(event); ok && a.missingTexts != nil {
		a.missingTexts.StartMissingTextFetch(ctx, false)
	}
	return nil
}

// Mount registers the importer API, the commands and the agent tool url_import on s over the host
// given. Every fetcher is opened by open. The fetches end with s.
func (a *App) Mount(s *server.Server, hosted link.Host, open openFetcher) error {
	tools := download.Tools{Runner: process.NewRunner(clock.System{}), Files: tempfiles.Files{}, Paths: tempfiles.Files{}, Web: webpage.New(), Output: ytdlpjson.Output{}}
	f := fetchers.New(func(programs fetch.Config) ports.Fetcher { return open(tools, programs) })
	work := link.NewBackground(hosted)
	links := newUseCases(hosted, work, f.GetFetcher, f.GetSettings)
	a.missingTexts = links.missingTexts
	commands, err := newCommands(links)
	// gomutants:disable-next-line BRANCH_IF reason="newCommands with static command IDs never returns an error"
	if err != nil {
		return err
	}
	s.SetConfigure(func(ctx context.Context, values map[string]string) error {
		a.missingTexts.Configure(ctx, func() { f.UpdateConfig(values) })
		return nil
	})
	// gomutants:disable-next-line BRANCH_IF reason="mountAPI with static service and method constants never returns an error"
	if err := mountAPI(s, links); err != nil {
		return err
	}
	registry, err := NewTools(links.importer).BuildRegistry()
	// gomutants:disable-next-line BRANCH_IF reason="The registry has one valid static tool and fixed input and output schemas."
	if err != nil {
		return err
	}
	command.Mount(s, commands)
	registry.Mount(s)
	s.AddCloser(func() error {
		work.Close()
		return f.Close()
	})
	return nil
}

// MountFromEnv mounts the plugin over the host the process was started for.
func (a *App) MountFromEnv(s *server.Server) error {
	endpoint, err := hostcall.ReadEnv()
	if err != nil {
		return err
	}
	return a.Mount(s, openHostAt(endpoint), chooseFetcherOpener(openDownloader))
}

// vaultFiles reads and scans the files of a vault through the reader and the writer of its file client, names the
// vault through the selector of its vault client, and lists its notes of a type through the lookup of its note client.
type vaultFiles struct {
	host.FileReader
	host.FileWriter
	host.VaultSelector
	host.NoteLookup
}

// openFetcher opens the fetcher of the programs the settings name.
type openFetcher func(tools download.Tools, programs fetch.Config) ports.Fetcher

func openDownloader(tools download.Tools, programs fetch.Config) ports.Fetcher {
	return download.Open(tools, programs)
}
