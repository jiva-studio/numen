// Package service is the backend of the tags plugin: it builds the host clients and the cache of the
// tags, registers the tools tag_list, tag_add, tag_remove and tag_rename, the query functions hasTag, hasTagExactly
// and hasAnyTag and the service of its frontend, and brings the tags up to date on each onFilesChanged event.
package service

import (
	"context"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/hostcall"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/searchfunction"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"

	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/internal/adapter/storefile"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/edittags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/listtags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/settags"
	"github.com/jiva-studio/numen/plugins/tools-taxonomy/backend/usecase/tagcache"
)

// Open returns the frontmatter, the feed and the store folder of a vault.
type Open func(id domain.VaultID) tagcache.Vault

func openHostAt(endpoint hostcall.Endpoint) Open {
	client := host.NewHost(endpoint)
	store := host.NewStoreClient(endpoint)
	return func(id domain.VaultID) tagcache.Vault {
		vault := client.With(id)
		return tagcache.Vault{Frontmatter: vault.Notes, Feed: vault.Files, Store: store.With(id), Properties: vault.Notes, Files: vault.Files}
	}
}

// App is the tools and the query functions of the plugin and its handler of the events of the host, over one cache of tags.
type App struct {
	cache     *tagcache.Caches
	setter    *settags.UseCase
	lister    *listtags.UseCase
	tools     *tools.Registry
	functions *searchfunction.Registry
}

// NewApp returns the plugin over the vaults open returns.
func NewApp(open Open) (*App, error) {
	cache := tagcache.New(open, storefile.Tags{})
	editor := edittags.New(cache, func(id domain.VaultID) edittags.Vault {
		vault := open(id)
		return edittags.Vault{Files: vault.Files, Properties: vault.Properties}
	})
	registry, err := newTools(cache, editor)
	if err != nil {
		return nil, err
	}
	functions, err := newFunctions(cache)
	if err != nil {
		return nil, err
	}
	setter := settags.New(cache, func(id domain.VaultID) settags.Vault {
		vault := open(id)
		return settags.Vault{Properties: vault.Properties, Store: vault.Store}
	}, storefile.Recent{})
	return &App{cache: cache, setter: setter, lister: listtags.New(cache, setter), tools: registry, functions: functions}, nil
}

// Run serves the plugin over the host the environment names.
func Run() {
	var app *App
	server.Run(func(s *server.Server) (err error) {
		app, err = Start(s)
		return err
	}, server.WithEventHandler(func(ctx context.Context, event string) error { return app.HandleEvent(ctx, event) }))
}

// ServeLinked returns the handler of the plugin linked into a host, over the host vars names.
func ServeLinked(vars map[string]string) (http.Handler, error) {
	var app *App
	return server.NewLinkedHandlerWithOptions(vars, func(s *server.Server) (err error) {
		app, err = Start(s)
		return err
	}, server.WithEventHandler(func(ctx context.Context, event string) error { return app.HandleEvent(ctx, event) }))
}

// Start builds the plugin over the host s calls and mounts it on s.
func Start(s *server.Server) (*App, error) {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return nil, err
	}
	app, err := NewApp(openHostAt(endpoint))
	if err != nil {
		return nil, err
	}
	app.Mount(s)
	return app, nil
}

// Mount registers the tool, the query functions and the service of the frontend on s.
func (a *App) Mount(s *server.Server) {
	a.Tools().Mount(s)
	a.Functions().Mount(s)
	mountAPI(s, a.cache, a.setter, a.lister)
}

// Tools is the registry of the tools tag_list, tag_add, tag_remove and tag_rename.
func (a *App) Tools() *tools.Registry { return a.tools }

// HandleEvent brings the tags of the vault an onFilesChanged event names up to date with its file change
// feed, and ignores any other event.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	id, ok := host.ReadFilesChangedEvent(event)
	if !ok {
		return nil
	}
	return a.cache.UpdateVault(ctx, id)
}

// Functions is the registry of the query functions hasTag, hasTagExactly and hasAnyTag.
func (a *App) Functions() *searchfunction.Registry { return a.functions }
