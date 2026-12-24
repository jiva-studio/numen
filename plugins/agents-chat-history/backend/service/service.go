// Package service mounts the chat archive on the plugin server.
package service

import (
	"context"
	"errors"
	"sync"

	"github.com/jiva-studio/numen/libs/plugin/sdk-go/clock"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/host/domain"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/server"
	"github.com/jiva-studio/numen/libs/plugin/sdk-go/tools"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/domain/conversation"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/internal/adapter/records"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/ports"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
)

type histories struct {
	mu       sync.Mutex
	stores   map[domain.VaultID]*archive.Archive
	open     func(domain.VaultID) records.Folder
	clock    ports.Clock
	lifetime context.Context
}

// Mount exposes the archive to windows over the service declared in the manifest.
func Mount(s *server.Server) error {
	endpoint, err := s.GetHostEndpoint()
	if err != nil {
		return err
	}
	client := host.NewStoreClient(endpoint)
	lifetime, stop := context.WithCancel(context.Background())
	s.AddCloser(func() error { stop(); return nil })
	history := &histories{
		mu:       sync.Mutex{},
		stores:   map[domain.VaultID]*archive.Archive{},
		open:     func(id domain.VaultID) records.Folder { return client.With(id) },
		clock:    clock.System{},
		lifetime: lifetime,
	}
	registry := tools.New()
	if err := history.registerTools(registry); err != nil {
		return err
	}
	registry.Mount(s)
	methods := s.NewAPI(api.Service)
	server.Handle(methods, api.MethodBeginTurn, history.beginTurn)
	server.Handle(methods, api.MethodAppendOutput, history.appendOutput)
	server.Handle(methods, api.MethodFinishTurn, history.finishTurn)
	server.Handle(methods, api.MethodListChats, history.listChats)
	server.Handle(methods, api.MethodGetMessages, history.getMessages)
	server.Handle(methods, api.MethodRenameChat, history.renameChat)
	server.Handle(methods, api.MethodDeleteChat, history.deleteChat)
	server.Stream(methods, api.MethodWatchChanges, history.watchChanges)
	return methods.Err()
}

func (h *histories) getArchive(ctx context.Context, requested string) (*archive.Archive, error) {
	id := host.GetRequestVault(server.GetHeader(ctx))
	if id == "" || id != domain.VaultID(requested) {
		return nil, server.NewAPIError(server.CodeFailedPrecondition, "the request must name the vault of the window")
	}
	return h.getVaultArchive(id), nil
}

func (h *histories) getVaultArchive(id domain.VaultID) *archive.Archive {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.stores[id] == nil {
		h.stores[id] = archive.New(string(id), records.New(h.open(id)), h.clock)
	}
	return h.stores[id]
}

func getError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, conversation.ErrInvalid):
		return server.NewAPIError(server.CodeInvalidArgument, err.Error())
	case errors.Is(err, conversation.ErrMissing), errors.Is(err, host.ErrUnknownVault):
		return server.NewAPIError(server.CodeNotFound, err.Error())
	case errors.Is(err, conversation.ErrConflict):
		return server.NewAPIError(server.CodeFailedPrecondition, err.Error())
	default:
		return server.NewAPIError(server.CodeUnavailable, "the chat archive could not be read or saved")
	}
}
