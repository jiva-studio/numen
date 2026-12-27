// Package service mounts the chat archive on the plugin server.
package service

import (
	"context"
	"errors"
	"net/http"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/chathistory"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/contracts/collection"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/index"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/policyfile"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type histories struct {
	vaults    *archive.Vaults
	retention deviceRetention
}

// App receives index events for the mounted archive.
type App struct {
	vaults *archive.Vaults
}

// Mount exposes the archive to windows over the service declared in the manifest.
func (a *App) Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	directory, err := s.GetDataDir()
	if err != nil {
		return err
	}
	store := policyfile.New(directory)
	policy, err := store.Read()
	if err != nil {
		return err
	}
	client := host.NewStoreClient(endpoint)
	vaults := archive.NewVaults(func(id string) ports.Records {
		return records.New(client.With(domain.VaultID(id)))
	}, clock.System{})
	s.AddCloser(vaults.Close)
	a.vaults = vaults
	s.SetUpdateConfig(vaults.Configure)
	vaults.SetIndex(context.Background(), index.New(host.NewCollectionClient(endpoint, chathistory.Collection)))
	history := &histories{vaults: vaults, retention: deviceRetention{
		registry: host.NewHost(endpoint).Vaults, store: store, confirmation: new(archive.DeviceConfirmation),
	}}
	history.restoreRetention(policy)
	host.MountStoreOwner(s, api.Service, vaults.PrepareClear, vaults.FinishClear)
	s.RegisterAuthenticated(http.MethodPost+" "+collection.Path, http.HandlerFunc(history.readSources))
	registry := tools.New()
	if err := history.registerTools(registry, s.Lifecycle()); err != nil {
		return err
	}
	registry.Mount(s)
	methods := s.NewAPI(api.Service)
	server.Handle(methods, api.MethodBeginTurn, history.beginTurn)
	server.Handle(methods, api.MethodFinishTurn, history.finishTurn)
	server.Handle(methods, api.MethodListChats, history.listChats)
	server.Handle(methods, api.MethodGetMessages, history.getMessages)
	server.Handle(methods, api.MethodRenameChat, history.renameChat)
	server.Handle(methods, api.MethodDeleteChat, history.deleteChat)
	server.Handle(methods, api.MethodGetRetention, history.getRetention)
	server.Handle(methods, api.MethodPreviewRetention, history.getRetentionPreview)
	server.Handle(methods, api.MethodConfirmRetention, history.confirmRetention)
	server.Handle(methods, api.MethodRefreshRetention, history.refreshRetention)
	server.Stream(methods, api.MethodWatchChanges, history.watchChanges)
	return methods.Err()
}

// HandleEvent asks the publication worker to check the indexed collection.
func (a *App) HandleEvent(ctx context.Context, event string) error {
	id, ok := host.ReadIndexChangedEvent(event)
	if !ok {
		return nil
	}
	if a.vaults != nil {
		a.vaults.CheckIndex(ctx, string(id))
	}
	return nil
}

func (h *histories) getArchive(ctx context.Context, requested string) (*archive.Archive, error) {
	id := host.GetRequestVault(server.GetHeader(ctx))
	if id == "" || id != domain.VaultID(requested) {
		return nil, server.NewAPIError(server.CodeFailedPrecondition, "the request must name the vault of the window")
	}
	return h.vaults.GetArchive(ctx, requested), nil
}

func getError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, conversation.ErrInvalid):
		return server.NewAPIError(server.CodeInvalidArgument, err.Error())
	case errors.Is(err, conversation.ErrMissing), errors.Is(err, host.ErrUnknownVault):
		return server.NewAPIError(server.CodeNotFound, err.Error())
	case errors.Is(err, conversation.ErrCorrupt):
		return server.NewAPIError(server.CodeFailedPrecondition, "the chat catalog is missing or damaged")
	case errors.Is(err, conversation.ErrConflict):
		return server.NewAPIError(server.CodeFailedPrecondition, err.Error())
	default:
		return server.NewAPIError(server.CodeUnavailable, "the chat archive could not be read or saved")
	}
}
