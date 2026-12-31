package service

import (
	"context"
	"time"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/api"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/adapter/clock"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/internal/adapter/pdfium"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/document"
	"github.com/jiva-studio/numen/plugins/readers-pdf/backend/usecase/extract"
)

// ShownVault names the vault the host shows, whose feed the plugin follows when it starts.
type ShownVault interface {
	GetVault(ctx context.Context) (domain.Vault, error)
}

// App is the backend of the plugin: Mount registers its services over the host the environment names,
// and HandleEvent follows the file change feed of the vault an onFilesChanged event names.
type App struct {
	follower *extract.Follower
}

func NewApp() *App { return &App{follower: nil} }

// Mount registers the plugin's services on s and follows the feed of the shown vault.
func (a *App) Mount(s *server.Server) error {
	texts, err := host.NewTextClientFromEnv()
	// gomutants:disable-next-line BRANCH_IF reason="The store client reads the same host endpoint and returns the same missing host error."
	if err != nil {
		return err
	}
	store, err := host.NewStoreClientFromEnv()
	// gomutants:disable-next-line BRANCH_IF reason="The text client has already read the same host endpoint from the environment."
	if err != nil {
		return err
	}
	vaults, err := host.NewHostFromEnv()
	// gomutants:disable-next-line BRANCH_IF reason="The text client has already read the same host endpoint from the environment."
	if err != nil {
		return err
	}
	queue, err := host.NewQueueClientFromEnv()
	// gomutants:disable-next-line BRANCH_IF reason="The text client has already read the same host endpoint from the environment."
	if err != nil {
		return err
	}
	workers := pdfium.New(func(d time.Duration, f func()) pdfium.Timer { return clock.StartTimer(d, f) })
	a.follower, err = mountClients(s, vaults, texts, store, queue, workers)
	// gomutants:disable-next-line RETURN_ERROR_NIL reason="Mounting uses a valid service name and a single registration in an empty command registry."
	return err
}

// HandleEvent follows the feed of the vault an onFilesChanged event names, in the background, and
// ignores any other event.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	vault, ok := host.ReadFilesChangedEvent(event)
	if ok && a.follower != nil {
		a.follower.Wake(ctx, vault)
	}
	return nil
}

func mountClients(
	s *server.Server, vaults *host.Host, texts *host.TextClient, store *host.StoreClient, queue host.Queue, workers *pdfium.Workers,
) (*extract.Follower, error) {
	s.SetUpdateConfig(func(values map[string]string) { pdfium.Configure(workers, values) })
	reader := document.NewReader(
		func(id domain.VaultID) host.FileReader { return vaults.Files.With(id) },
		func(id domain.VaultID) document.LiveTexts { return texts.With(id) },
		openPages(workers),
	)
	writer := extract.NewWriter(
		func(id domain.VaultID) extract.Files {
			return vaultFiles{vaults.Files.With(id), vaults.Vaults.With(id)}
		},
		func(id domain.VaultID) host.TextVersions { return texts.With(id) },
		queue, workers, pdfium.ReportError,
	)
	follower := extract.NewFollower(writer, func(id domain.VaultID) extract.Feed {
		return extract.Feed{Changes: vaults.Files.With(id), Store: store.With(id)}
	}, pdfium.ReportError)
	// gomutants:disable-next-line BRANCH_IF reason="The document API names are valid and the fresh registry holds one command."
	if err := mount(s, reader, writer, follower, pdfium.ReportError); err != nil {
		return nil, err
	}
	followShownVault(s, vaults.Vaults, follower)
	return follower, nil
}

func openPages(workers *pdfium.Workers) document.OpenPages {
	return func(raw []byte) (document.PageScan, error) { return workers.OpenBytes(raw) }
}

func mount(
	s *server.Server, reader *document.Reader, writer *extract.Writer, follower *extract.Follower, report func(what string, err error),
) error {
	// gomutants:disable-next-line BRANCH_IF reason="The service and both document method names are valid constants."
	if err := NewDocumentServer(reader, report).Mount(s.NewAPI(api.Service)); err != nil {
		return err
	}
	s.RegisterRoute(pagesPattern, NewPageServer(reader, report))
	commands, err := newCommands(writer)
	// gomutants:disable-next-line BRANCH_IF reason="The only registration is the first command of a fresh registry."
	if err != nil {
		return err
	}
	command.Mount(s, commands)
	s.AddCloser(func() error {
		follower.Close()
		writer.Close()
		return nil
	})
	return nil
}

func followShownVault(s *server.Server, shown ShownVault, follower *extract.Follower) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if v, err := shown.GetVault(ctx); err == nil {
			follower.Wake(ctx, v.ID)
		}
	}()
	s.AddCloser(func() error {
		cancel()
		<-done
		return nil
	})
}

// vaultFiles reads the files of a vault through the reader of its file client, and its name through the selector of its vault client.
type vaultFiles struct {
	host.FileReader
	host.VaultSelector
}
