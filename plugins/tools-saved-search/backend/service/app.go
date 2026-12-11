// Package service is the backend of the saved search plugin: it builds the host clients, the settings and
// the runs of the saved searches, registers the tools and the service of the tab, and
// handles the index changes of the host.
package service

import (
	"context"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/command"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/api"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/logging"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/random"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/recordjson"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/internal/adapter/settings"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/ports"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/refresh"
	"github.com/jiva-studio/numen/plugins/tools-saved-search/backend/usecase/savedsearch"
)

// Hosts is what the plugin works through the host: the vaults it opens, the window and the task list.
type Hosts struct {
	Open   func(id domain.VaultID) refresh.Vault
	Window ports.Window
	Tasks  ports.Tasks
}

// App is the backend of the plugin. NewApp makes one.
type App struct {
	open     func() (Hosts, error)
	settings *settings.Store
	clock    ports.Clock
	timer    ports.Timer
	parts    *parts
	mu       sync.Mutex
	isClosed bool
	cancels  []context.CancelFunc
}

// parts are what the hosts are worked through, built once.
type parts struct {
	hosts       Hosts
	batch       *refresh.Batch
	interactive *refresh.Interactive
	view        *refresh.View
	notes       *savedsearch.UseCase
}

func newApp(open func() (Hosts, error), current *settings.Store, clk ports.Clock, timer ports.Timer) *App {
	return &App{
		open:     open,
		settings: current,
		clock:    clk,
		timer:    timer,
		parts:    nil,
		mu:       sync.Mutex{},
		isClosed: false,
		cancels:  nil,
	}
}

// NewApp returns the backend that connects to the host the process was launched for when it is mounted;
// the server mounts it before it serves a call or an event.
func NewApp() *App {
	return newApp(openFromEnv, settings.NewStore(), clock.System{}, clock.System{})
}

// Mount registers the tools, the settings and the service of the tab on the server.
func (a *App) Mount(s *server.Server) error {
	built, err := a.getParts()
	if err != nil {
		return err
	}
	s.AddCloser(func() error {
		a.closeRuns(built)
		return nil
	})
	registry, err := a.newRegistry(built)
	if err != nil {
		return err
	}
	s.SetConfigure(func(ctx context.Context, values map[string]string) error {
		a.updateSettings(ctx, built, values)
		return nil
	})
	commands, err := newCommands(built)
	if err != nil {
		return err
	}
	command.Mount(s, commands)
	registry.Mount(s)
	service := s.NewAPI(api.Service)
	server.Handle(service, api.MethodGetResults, func(ctx context.Context, req api.GetResultsRequest) (api.GetResultsResponse, error) {
		return getResults(ctx, built, req)
	})
	server.Stream(service, api.MethodWatchResults, func(ctx context.Context, req api.WatchResultsRequest, send func(api.ResultsChange) error) error {
		return watchResults(ctx, built, req, send)
	})
	server.Handle(service, api.MethodUpdateSearch, func(ctx context.Context, req api.UpdateSearchRequest) (api.UpdateSearchResponse, error) {
		return updateSearch(ctx, built, req)
	})
	server.Handle(service, api.MethodListSearchFunctions, func(ctx context.Context, _ api.ListSearchFunctionsRequest) (api.ListSearchFunctionsResponse, error) {
		return listSearchFunctions(ctx, built)
	})
	return service.Err()
}

// HandleEvent marks the saved searches of a vault whose index changed stale and starts the run of the ones
// that are due in the background. Every other event is ignored.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	vault, isIndexChange := host.ReadIndexChangedEvent(event)
	if !isIndexChange {
		return nil
	}
	built, err := a.getParts()
	if err != nil {
		return err
	}
	if err := built.batch.MarkStale(ctx, vault); err != nil {
		return err
	}
	a.startRunDue(ctx, built, vault)
	return nil
}

func (a *App) updateSettings(ctx context.Context, built *parts, values map[string]string) {
	a.settings.Update(values)
	for _, vault := range built.batch.ListVaults() {
		a.startRunDue(ctx, built, vault)
	}
}

func (a *App) startRunDue(ctx context.Context, built *parts, vault domain.VaultID) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.isClosed {
		return
	}
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	a.cancels = append(a.cancels, cancel)
	built.batch.StartRunDue(runCtx, vault)
}

func (a *App) closeRuns(built *parts) {
	a.mu.Lock()
	a.isClosed = true
	cancels := a.cancels
	a.cancels = nil
	a.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
	built.interactive.Wait()
}

func (a *App) getParts() (*parts, error) {
	if a.parts != nil {
		return a.parts, nil
	}
	hosts, err := a.open()
	if err != nil {
		return nil, err
	}
	a.parts = a.newParts(hosts)
	return a.parts, nil
}

func (a *App) newParts(hosts Hosts) *parts {
	batch, interactive, view := refresh.New(refresh.Dependencies{Open: hosts.Open, Tasks: hosts.Tasks, Log: logging.Log{}, Timer: a.timer}, a.settings.GetSettings, a.clock)
	notes := savedsearch.New(savedsearch.Dependencies{
		Open:        func(id domain.VaultID) ports.Notes { return hosts.Open(id).Notes },
		Runner:      interactive,
		GetSettings: a.getNoteSettings,
		Clock:       a.clock,
		Entropy:     random.Entropy{},
	})
	return &parts{hosts: hosts, batch: batch, interactive: interactive, view: view, notes: notes}
}

func (a *App) getNoteSettings() savedsearch.Settings {
	return savedsearch.Settings{DefaultFolder: a.settings.GetDefaultFolder()}
}

func openFromEnv() (Hosts, error) {
	client, err := host.NewHostFromEnv()
	if err != nil {
		return Hosts{}, err
	}
	search, err := host.NewSearchClientFromEnv()
	if err != nil {
		return Hosts{}, err
	}
	store, err := host.NewStoreClientFromEnv()
	if err != nil {
		return Hosts{}, err
	}
	queue, err := host.NewQueueClientFromEnv()
	if err != nil {
		return Hosts{}, err
	}
	open := func(id domain.VaultID) refresh.Vault {
		vault := client.With(id)
		return refresh.Vault{Notes: noteFiles{vault.Files, vault.Files, vault.Notes}, Lookup: vault.Notes, Search: search.With(id), Store: store.With(id), Records: recordjson.Codec{}}
	}
	return Hosts{Open: open, Window: client.Vaults, Tasks: queue}, nil
}

// noteFiles reads, writes and scans the files of a vault through the reader and the writer of its file client, and
// lists its notes of a type through the lookup of its note client.
type noteFiles struct {
	host.FileReader
	host.FileWriter
	host.NoteLookup
}
