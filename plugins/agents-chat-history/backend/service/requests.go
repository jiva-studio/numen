package service

import (
	"context"

	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/api"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/usecase/archive"
	"github.com/jiva-studio/numen/plugins/agents-chat-history/backend/wire/chatwire"
)

func (h *histories) beginTurn(ctx context.Context, req api.BeginTurnRequest) (api.BeginTurnResponse, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return api.BeginTurnResponse{}, err
	}
	receipt, err := chat.BeginTurn(ctx, chatwire.ReadStart(req))
	return chatwire.WriteReceipt(receipt), getError(err)
}

func (h *histories) appendOutput(ctx context.Context, req api.OutputRequest) (struct{}, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, getError(chat.AppendOutput(ctx, chatwire.ReadOutput(req)))
}

func (h *histories) finishTurn(ctx context.Context, req api.OutputRequest) (struct{}, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, getError(chat.FinishTurn(ctx, chatwire.ReadOutput(req)))
}

func (h *histories) listChats(ctx context.Context, req api.ListChatsRequest) (api.ListChatsResponse, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return api.ListChatsResponse{}, err
	}
	list, err := chat.ListChats(ctx, chatwire.ReadQuery(req))
	return chatwire.WriteList(list), getError(err)
}

func (h *histories) getMessages(ctx context.Context, req api.GetMessagesRequest) (api.GetMessagesResponse, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return api.GetMessagesResponse{}, err
	}
	page, err := chat.GetMessages(ctx, chatwire.ReadSelection(req))
	return chatwire.WritePage(page), getError(err)
}

func (h *histories) searchChats(ctx context.Context, req api.SearchChatsRequest) (api.SearchChatsResponse, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return api.SearchChatsResponse{}, err
	}
	hits, err := archive.SearchChats(ctx, chat, chatwire.ReadSearch(req))
	return chatwire.WriteHits(hits), getError(err)
}

func (h *histories) renameChat(ctx context.Context, req api.RenameChatRequest) (struct{}, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, getError(chat.Rename(ctx, req.ChatID, req.Title))
}

func (h *histories) deleteChat(ctx context.Context, req api.DeleteChatRequest) (struct{}, error) {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return struct{}{}, err
	}
	return struct{}{}, getError(chat.Delete(ctx, req.ChatID))
}

func (h *histories) watchChanges(ctx context.Context, req api.WatchChangesRequest, send func(api.Change) error) error {
	chat, err := h.getArchive(ctx, req.VaultID)
	if err != nil {
		return err
	}
	revision := req.Revision
	for {
		next, err := chat.Watch(ctx, revision)
		if err != nil {
			return getError(err)
		}
		if err := send(api.Change{Revision: next}); err != nil {
			return err
		}
		revision = next
	}
}
